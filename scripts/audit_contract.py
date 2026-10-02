#!/usr/bin/env python3
"""前后端路由契约比对（跨层集合差）。

为什么需要它
------------
本项目三轮独立审计的共同结论：缺陷不是"没做"，而是"做了但没接通"。
  - AI 识别      前端做了、后端做了、请求体格式对不上
  - 满意度调研    前后端全做完、差一个 /admin 前缀
  - 积分流水      模型/仓储/前端API/测试四层齐备、中间 handler 是空的
这类缺陷单元测试抓不到（各层内部自洽）、代码评审抓不到（评审只看单个 PR）、
人工目测抓不到（要同时记住 110 条后端路由和 93 个前端调用点）。
只有机械化的跨层集合差能抓到。

用法
----
    python scripts/audit_contract.py            # 报告模式，永远 exit 0
    python scripts/audit_contract.py --strict   # CI 模式，发现非白名单缺口 exit 1

扫描器覆盖面自证（重要）
------------------------
第一版脚本只匹配 `http.get(`，漏掉了 `api.get(`，一度得出"后台端点全部命中"的
错误结论 —— 而全项目唯一一个用不同导入名的文件，恰好就是唯一一个路径写错的文件。
教训：任何"扫描得出零缺陷"的结论，必须先自证扫描器覆盖面。
因此本脚本用 `<任意标识符>.get/post/put/delete(` 通配，并在报告中打印
"请求前缀分布"，任何新出现的前缀都会显式暴露，不会被静默吞掉。
"""

from __future__ import annotations

import argparse
import collections
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
API_PREFIX = '/api/v1'

# ---------------------------------------------------------------------------
# 白名单：已知且已判定合理的差异。每一条都必须写清理由，禁止无理由静默。
# ---------------------------------------------------------------------------

# 前端调用了、但后端没有 HTTP 路由 —— 合理项
FE_ONLY_ALLOW = {
    # WebSocket 连接串由 utils/ws.ts 拼接，不是 HTTP 路由，扫描器会把它误当 URL
    ':p/ws/notify?token=:p',
    # frontend-mini-component/src/api/index.js:54
    #   axios.post(`${API_BASE}/auth/refresh`, ...) —— 刷新 token 刻意绕过实例拦截器
    #   防止 401 递归，因此写成绝对 URL 模板串。后端 /api/v1/auth/refresh 是存在的，
    #   归一化后变成 ':p/auth/refresh' 只是模板变量造成的形态差异，非缺口。
    ':p/auth/refresh',
}

# 后端注册了、但前端不调用 —— 合理项
BE_ONLY_ALLOW = {
    # 开放 API：供第三方 / 碳普惠平台调用，前端本就不该调（R12 第三波设计）
    '/api/v1/open/carbon',
    '/api/v1/open/carbon/:p',
    '/api/v1/open/cert/verify/:p',
    '/api/v1/open/leaderboard/team',
    '/api/v1/open/org-cert/:p',
    '/api/v1/carbon/public',
    # 运维探针
    '/health',
    # WebSocket：前端经 utils/ws.ts 连接，非 HTTP url 字面量
    '/ws/dashboard',
    '/ws/leaderboard',
    '/ws/notify',
}

SKIP_DIR_TOKENS = ('node_modules', '.git', 'dist', 'coverage', '.output')


def walk(base: str, exts: tuple[str, ...]):
    for dirpath, _dirnames, filenames in os.walk(base):
        norm_dir = dirpath.replace('\\', '/')
        if any(tok in norm_dir for tok in SKIP_DIR_TOKENS):
            continue
        for name in filenames:
            if name.endswith(exts):
                yield os.path.join(dirpath, name)


def norm(path: str) -> str:
    """把路径参数归一化成 :p，让前后端可比。"""
    path = re.sub(r'\$\{[^}]*\}', ':p', path)
    path = re.sub(r':[A-Za-z_][A-Za-z0-9_]*', ':p', path)
    path = re.sub(r'/+', '/', path)
    return path.rstrip('/') or '/'


def read(path: str) -> str:
    with open(path, encoding='utf-8', errors='ignore') as fh:
        return fh.read()


# ---------------------------------------------------------------------------
# 后端：递归还原 Group 变量链后再拼路由
#   路由散落在嵌套 Group 中（/api/v1 -> /admin -> /carbon-coefficients），
#   只 grep 路由字面量会得到残缺片段，比对必然全是假阳性。
# ---------------------------------------------------------------------------
RX_GROUP = re.compile(r'(\w+)\s*:?=\s*(\w+)\.Group\(\s*"([^"]*)"')
# 捕获路由行尾部实参，用于识别内联中间件（如 auth.POST("/login", authLimiter, h)）
RX_ROUTE = re.compile(r'\b(\w+)\.(GET|POST|PUT|DELETE|PATCH)\(\s*"([^"]*)"([^\n]*)')
RX_USE = re.compile(r'\b(\w+)\.Use\(([^\n]*)')
# 任何由 middleware.RateLimit(...) 赋值出来的变量都算限流器，不硬编码变量名
RX_LIMITER_DEF = re.compile(r'(\w+)\s*:?=\s*middleware\.RateLimit\(')

AUTH_MW = ('AuthRequired', 'AdminAuth', 'MAdminAuth', 'APIKeyAuth')

# 凭据类端点：拿 token 之前不可能要求 token，所以它们**合法地**无鉴权，
# 但正因如此必须有限流做补偿性防护。
RX_CREDENTIAL = re.compile(r'/(login|register|refresh|wechat-login)$')

# 合法的无鉴权写操作。除凭据端点外，任何 POST/PUT/DELETE 都必须有鉴权。
PUBLIC_WRITE_ALLOW = {
    '/api/v1/auth/logout',   # 登出为幂等清理，无鉴权可接受
}


def scan_backend():
    """返回 (路由表, 路由 -> 中间件能力标签)。

    第四轮审计教训：「中间件写对了」和「中间件套上了」是两件事。
    5 个凭据入口里 4 个套了限流，漏掉的那个（/api/v1/m/login）旁边就是
    受保护的 mAuth 子组，视觉上极像已保护。单测抓不到（直接调 handler，
    不经路由组），契约测试也抓不到（请求能通，只是没限流）。
    只有把路由树和中间件链一起展开做覆盖比对才会显形。
    """
    group_def: dict[str, tuple[str, str]] = {}
    group_mw: dict[str, list[str]] = collections.defaultdict(list)
    limiters: set[str] = set()
    routes: list[tuple[str, str, str, str]] = []

    for path in walk(os.path.join(ROOT, 'backend'), ('.go',)):
        if path.endswith('_test.go'):
            continue
        src = read(path)
        for m in RX_GROUP.finditer(src):
            group_def[m.group(1)] = (m.group(2), m.group(3))
        for m in RX_USE.finditer(src):
            group_mw[m.group(1)].extend(re.findall(r'\w+', m.group(2)))
        limiters.update(m.group(1) for m in RX_LIMITER_DEF.finditer(src))
        for m in RX_ROUTE.finditer(src):
            routes.append((m.group(1), m.group(2), m.group(3), m.group(4)))

    def resolve(var: str, depth: int = 0) -> str:
        if depth > 12 or var not in group_def:
            return ''
        parent, prefix = group_def[var]
        return resolve(parent, depth + 1) + prefix

    def resolve_mw(var: str, depth: int = 0) -> list[str]:
        if depth > 12:
            return []
        parent = group_def.get(var, ('', ''))[0]
        inherited = resolve_mw(parent, depth + 1) if parent else []
        return inherited + group_mw.get(var, [])

    table: dict[str, set[str]] = collections.defaultdict(set)
    chains: dict[str, list[str]] = {}
    for var, method, path, tail in routes:
        key = norm(resolve(var) + path)
        table[key].add(method)
        tokens = resolve_mw(var) + re.findall(r'\w+', tail)
        tag = []
        if any(t in limiters for t in tokens):
            tag.append('limit')
        if any(t in AUTH_MW for t in tokens):
            tag.append('auth')
        chains['%s %s' % (method, key)] = tag
    return table, chains


def check_authz(chains: dict[str, list[str]]) -> list[str]:
    """对中间件链做规则断言，返回违规描述列表。"""
    bad: list[str] = []
    for sig, tags in sorted(chains.items()):
        method, key = sig.split(' ', 1)
        if RX_CREDENTIAL.search(key) and 'limit' not in tags:
            bad.append('%s  凭据端点缺限流（撞库 + bcrypt CPU 放大）' % sig)
        elif (method in ('POST', 'PUT', 'DELETE', 'PATCH')
                and 'auth' not in tags
                and not RX_CREDENTIAL.search(key)
                and key not in PUBLIC_WRITE_ALLOW):
            bad.append('%s  写操作端点无鉴权中间件' % sig)
    return bad


# ---------------------------------------------------------------------------
# 前端
# ---------------------------------------------------------------------------
RX_C_URL = re.compile(r"url\s*:\s*[`'\"]([^`'\"]+)")
# 通配任意导入名，避免重蹈"只扫 http. 漏掉 api." 的覆辙
RX_A_URL = re.compile(r"\b(\w+)\.(get|post|put|delete)\(\s*[`'\"]([^`'\"]+)")


def is_test_path(path: str) -> bool:
    p = path.replace('\\', '/')
    return '__tests__' in p or '/tests/' in p or p.endswith('.test.js') or p.endswith('.spec.js')


def scan_c_side() -> set[str]:
    urls: set[str] = set()
    base = os.path.join(ROOT, 'frontend-mini-program', 'src')
    for path in walk(base, ('.ts', '.js', '.vue')):
        if is_test_path(path):
            continue
        for m in RX_C_URL.finditer(read(path)):
            raw = m.group(1)
            if raw.startswith('/pages/'):  # 小程序页面路由，非 HTTP
                continue
            urls.add(norm(raw))
    return urls


def scan_admin_side() -> tuple[set[str], collections.Counter]:
    urls: set[str] = set()
    prefixes: collections.Counter = collections.Counter()
    base = os.path.join(ROOT, 'frontend-mini-component', 'src')
    for path in walk(base, ('.js', '.ts', '.vue')):
        if is_test_path(path):
            continue
        for m in RX_A_URL.finditer(read(path)):
            prefixes[m.group(1)] += 1
            urls.add(norm(m.group(3)))
    return urls, prefixes


# ---------------------------------------------------------------------------
def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--strict', action='store_true',
                        help='发现非白名单契约缺口时 exit 1（CI 模式）')
    parser.add_argument('--quiet', action='store_true', help='只打印缺口，不打印全量清单')
    args = parser.parse_args()

    backend, chains = scan_backend()
    fe_c = scan_c_side()
    fe_a, prefixes = scan_admin_side()

    def match(url: str) -> str | None:
        """前端 URL 通常省略 /api/v1（由 baseURL 补），两种形态都试。"""
        for candidate in (url, norm(API_PREFIX + url)):
            if candidate in backend:
                return candidate
        return None

    print('=' * 78)
    print('前后端路由契约比对')
    print('=' * 78)
    print('后端注册路由（归一化骨架）: %d' % len(backend))
    print('C 端调用端点               : %d' % len(fe_c))
    print('管理后台调用端点           : %d' % len(fe_a))
    print()
    print('管理后台请求前缀分布（覆盖面自证，出现陌生前缀请先确认扫描器是否遗漏）:')
    for name, count in prefixes.most_common():
        print('    %5d  %s.' % (count, name))

    if not args.quiet:
        print()
        print('-' * 78)
        print('后端全部注册路由')
        print('-' * 78)
        for key in sorted(backend):
            print('  %-11s %s' % (','.join(sorted(backend[key])), key))

    violations = 0

    for label, urls in (('C 端 frontend-mini-program', fe_c),
                        ('管理后台 frontend-mini-component', fe_a)):
        missing = sorted(u for u in urls if match(u) is None and u not in FE_ONLY_ALLOW)
        waived = sorted(u for u in urls if match(u) is None and u in FE_ONLY_ALLOW)
        print()
        print('-' * 78)
        print('%s → 后端无对应路由: %d 条（另有 %d 条已白名单）'
              % (label, len(missing), len(waived)))
        print('-' * 78)
        for u in missing:
            print('  [FAIL] %s' % u)
        for u in waived:
            print('  [WAIVED] %s' % u)
        violations += len(missing)

    used = {b for u in list(fe_c) + list(fe_a) if (b := match(u))}
    orphans = sorted(k for k in backend if k not in used and k not in BE_ONLY_ALLOW)
    print()
    print('-' * 78)
    print('后端已注册但前端从未调用: %d 条（已白名单 %d 条）'
          % (len(orphans), len(BE_ONLY_ALLOW)))
    print('-' * 78)
    for key in orphans:
        print('  [WARN] %-11s %s' % (','.join(sorted(backend[key])), key))

    authz_bad = check_authz(chains)
    print()
    print('-' * 78)
    print('鉴权覆盖面断言（凭据端点必须限流 / 写操作端点必须鉴权）: %d 条违规'
          % len(authz_bad))
    print('-' * 78)
    for item in authz_bad:
        print('  [AUTHZ] %s' % item)
    if not authz_bad:
        print('  全部通过。')

    print()
    if violations:
        print('契约缺口 %d 条 —— 前端在调用后端不存在的端点。' % violations)
    else:
        print('无契约缺口。')
    if orphans:
        print('孤儿路由 %d 条 —— 仅告警，不阻断（可能是功能未接入或纯攻击面）。' % len(orphans))

    if args.strict and (violations or authz_bad):
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
