#!/usr/bin/env python3
"""前后端路由契约比对（跨层集合差）+ 棘轮配额闸门（ratchet budget gate）。

为什么需要它
------------
本项目三轮独立审计的共同结论：缺陷不是"没做"，而是"做了但没接通"。
  - AI 识别      前端做了、后端做了、请求体格式对不上
  - 满意度调研    前后端全做完、差一个 /admin 前缀
  - 积分流水      模型/仓储/前端API/测试四层齐备、中间 handler 是空的
这类缺陷单元测试抓不到（各层内部自洽）、代码评审抓不到（评审只看单个 PR）、
人工目测抓不到（要同时记住 236 条后端路由和 151 个前端调用点）。
只有机械化的跨层集合差能抓到。

闸门哲学：棘轮配额（ratchet），不是软开关
------------------------------------------
一个永远不会变红的闸门等于没有闸门（continue-on-error 会把新引入的 45 条
缺口一并静默吞掉）；而一个永远红的闸门也没人看（所有人学会无视 CI）。
所以本闸门用「配额」而不是「跳过」：
  --max-contract-fail N  契约缺口 <= N 放行（并打印剩余额度），> N 判负。
  N 只能下降，不能上升 —— 每次修掉一批缺口就同步下调 N（见 ci.yml 常量）。

  ⚠️ 安全类发现（AUTHZ 鉴权覆盖面违规）**不受配额保护**：
     N 再大也吃不掉一条 AUTHZ 违规。预算可以买时间，买不到安全。

扫描器覆盖面自证（重要）
------------------------
第一版脚本只匹配 `http.get(`，漏掉了 `api.get(`，一度得出"后台端点全部命中"的
错误结论 —— 而全项目唯一一个用不同导入名的文件，恰好就是唯一一个路径写错的文件。
教训：任何"扫描得出零缺陷"的结论，必须先自证扫描器覆盖面。
因此本脚本用 `<任意标识符>.get/post/put/delete(` 通配，并在报告中打印
"请求前缀分布"，任何新出现的前缀都会显式暴露，不会被静默吞掉。
推论（铁律）：**一条检查如果什么都扫不到，必须报错**，而不是报"通过"。
  → 扫到 0 个前端文件 / 0 条后端路由，一律 exit 2 并明确报错（见 check_not_empty）。
  → `--self-test` 用正例/反例/空输入三个控制，自证"它能抓到该抓的、且不误报"。

白名单纪律
----------
每一条白名单必须带 reason（为什么可以豁免）+ owner（具体角色/人，禁止写"团队"
这类无主体词）+ expires（到期日）。缺任一字段 → exit 4；已过期 → exit 4。
理由很简单：无主无期的白名单，就是给"永久忽略"发的通行证。

用法
----
    python scripts/audit_contract.py                       # 报告模式，永不禁阻(axis=0)
    python scripts/audit_contract.py --strict              # CI 模式：缺口>0 即 exit 1
    python scripts/audit_contract.py --strict --max-contract-fail 45
                                                           # 棘轮配额模式
    python scripts/audit_contract.py --self-test           # 扫描器自身三控制自检
    python scripts/audit_contract.py --quiet               # 只打印缺口，不打印全量清单

退出码
------
    0  通过
    1  契约缺口超出配额（或 --strict 下存在缺口且未给配额）
    2  空扫描（0 个前端文件 / 0 条后端路由）—— 扫描器失效，禁止报绿
    3  AUTHZ 鉴权覆盖面违规 —— 不受配额保护
    4  白名单元数据不合规（缺 reason/owner/expires 或已过期）
"""

from __future__ import annotations

import argparse
import collections
import datetime
import io
import os
import re
import shutil
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
API_PREFIX = '/api/v1'

EXIT_OK = 0
EXIT_CONTRACT = 1
EXIT_EMPTY = 2
EXIT_AUTHZ = 3
EXIT_WAIVER = 4

SEP = '-' * 78


# ---------------------------------------------------------------------------
# 白名单：已知且已判定合理的差异。
# 每一条都必须带 reason / owner / expires，缺一视为非法（见 validate_waivers）。
# owner 必须是「能对这条豁免负责的具体角色」，禁止 "团队" 这类无主体词。
# ---------------------------------------------------------------------------

WAIVER_FIELDS = ('reason', 'owner', 'expires')

# owner 里出现这些词 = 没人负责 = 视为缺失
GENERIC_OWNERS = {
    '', '团队', 'team', '研发团队', '前端团队', '后端团队', '开发团队',
    '大家', '相关同学', 'todo', 'tbd', 'n/a', 'none', '-', '--',
}

RX_ISO_DATE = re.compile(r'^(\d{4})-(\d{2})-(\d{2})$')

# 前端调用了、但后端没有 HTTP 路由 —— 合理项
FE_WAIVERS: dict[str, dict[str, str]] = {
    ':p/ws/notify?token=:p': {
        'reason': ('WebSocket 连接串由 utils/ws.ts 拼接，不是 HTTP 路由，'
                   '扫描器会把相对路径形态误判为 URL 缺口'),
        'owner': '前端负责人 C 端 / frontend-mini-program 网络层 owner',
        'expires': '2027-06-30',
    },
    ':p/auth/refresh': {
        'reason': ('frontend-mini-component/src/api/index.js:54 '
                   'axios.post(`${API_BASE}/auth/refresh`) 刻意绕过实例拦截器'
                   '防止 401 递归，写成绝对 URL 模板串；后端 /api/v1/auth/refresh '
                   '确实存在，:p 只是模板变量造成的形态差异，非契约缺口'),
        'owner': '前端负责人 后台 / frontend-mini-component auth 拦截器 owner',
        'expires': '2027-06-30',
    },
}

# 后端注册了、但前端不调用 —— 合理项
BE_WAIVERS: dict[str, dict[str, str]] = {
    '/api/v1/open/carbon': {
        'reason': '开放 API：供第三方 / 碳普惠平台调用，前端本就不该调（R12 第三波设计）',
        'owner': '开放平台负责人 /api/v1/open owner',
        'expires': '2027-06-30',
    },
    '/api/v1/open/carbon/:p': {
        'reason': '开放 API：供第三方 / 碳普惠平台调用，前端本就不该调（R12 第三波设计）',
        'owner': '开放平台负责人 /api/v1/open owner',
        'expires': '2027-06-30',
    },
    '/api/v1/open/cert/verify/:p': {
        'reason': '开放 API：外部核验入口，前端不调用（R12 第三波设计）',
        'owner': '开放平台负责人 /api/v1/open owner',
        'expires': '2027-06-30',
    },
    '/api/v1/open/leaderboard/team': {
        'reason': '开放 API：对外排行榜，前端不调用（R12 第三波设计）',
        'owner': '开放平台负责人 /api/v1/open owner',
        'expires': '2027-06-30',
    },
    '/api/v1/open/org-cert/:p': {
        'reason': '开放 API：对外组织证书查询，前端不调用（R12 第三波设计）',
        'owner': '开放平台负责人 /api/v1/open owner',
        'expires': '2027-06-30',
    },
    '/api/v1/carbon/public': {
        'reason': '公开碳数据面：面向未登录访客，前端另有入口，此处为对外 OpenAPI 面',
        'owner': '开放平台负责人 /api/v1/open owner',
        'expires': '2027-06-30',
    },
    '/health': {
        'reason': '运维探针：由编排健康检查调用，不是业务端点',
        'owner': '运维负责人 / 可观测性与探针 owner',
        'expires': '2027-06-30',
    },
    '/ws/dashboard': {
        'reason': 'WebSocket：前端经 utils/ws.ts 连接，非 HTTP url 字面量',
        'owner': '前端负责人 C 端 / frontend-mini-program 网络层 owner',
        'expires': '2027-06-30',
    },
    '/ws/leaderboard': {
        'reason': 'WebSocket：前端经 utils/ws.ts 连接，非 HTTP url 字面量',
        'owner': '前端负责人 C 端 / frontend-mini-program 网络层 owner',
        'expires': '2027-06-30',
    },
    '/ws/notify': {
        'reason': 'WebSocket：前端经 utils/ws.ts 连接，非 HTTP url 字面量',
        'owner': '前端负责人 C 端 / frontend-mini-program 网络层 owner',
        'expires': '2027-06-30',
    },
    '/api/v1/exchange-orders/:p/cancel': {
        'reason': '取消兑换：C 端已接入（ExchangeOrders.vue → api.cancelExchangeOrder 模板串拼接），扫描器无法把 /exchange-orders/${id}/cancel 归一化成静态路由，故保留白名单',
        'owner': '后端负责人 / 兑换订单与积分回补 owner',
        'expires': '2027-06-30',
    },
}

SKIP_DIR_TOKENS = ('node_modules', '.git', 'dist', 'coverage', '.output')


# ---------------------------------------------------------------------------
# 通用工具
# ---------------------------------------------------------------------------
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
    # Gin 通配符（*uri 匹配剩余整段路径）同样是路径参数。
    # 不归一化会把「前端调 /resolve/<uri>、后端注册 /resolve/*uri」误报为缺口
    # —— 那是扫描器口径缺陷，不是契约缺口（误报会稀释真缺口的存在感）。
    path = re.sub(r'\*[A-Za-z_][A-Za-z0-9_]*', ':p', path)
    path = re.sub(r'/+', '/', path)
    return path.rstrip('/') or '/'


def read(path: str) -> str:
    with open(path, encoding='utf-8', errors='ignore') as fh:
        return fh.read()


def _emit(out, line: str = '') -> None:
    print(line, file=out)


# ---------------------------------------------------------------------------
# 白名单元数据校验（gate integrity）
# ---------------------------------------------------------------------------
def validate_waivers(today: str | None = None) -> list[str]:
    """每条白名单必须有 reason + owner(具体角色) + expires(未过期)。"""
    today = today or datetime.date.today().isoformat()
    bad: list[str] = []
    for label, table in (('FE', FE_WAIVERS), ('BE', BE_WAIVERS)):
        for key, meta in sorted(table.items()):
            for field in WAIVER_FIELDS:
                value = str(meta.get(field, '')).strip()
                if not value:
                    bad.append('%s 白名单 %s 缺 %s（无理由/无主/无期的豁免等于永久忽略）'
                               % (label, key, field))
            owner = str(meta.get('owner', '')).strip().lower()
            if owner in GENERIC_OWNERS:
                bad.append('%s 白名单 %s 的 owner 是无主体词 %r，必须写具体角色/责任人'
                           % (label, key, meta.get('owner', '')))
            expires = str(meta.get('expires', '')).strip()
            m = RX_ISO_DATE.match(expires)
            if not m:
                bad.append('%s 白名单 %s 的 expires %r 不是 YYYY-MM-DD'
                           % (label, key, expires))
            elif expires < today:
                bad.append('%s 白名单 %s 已于 %s 过期（续期或删除该豁免）'
                           % (label, key, expires))
    return bad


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
# 无鉴权的公开写操作：必须是**结构化豁免**，不是裸路径集合。
#
# 历史教训：这里原本是一个裸 set（{'/api/v1/auth/logout'}），没有任何理由、
# 没有任何责任人、没有到期日。那等于给"永久忽略"发了一张通行证 —— 与本脚本
# 在契约缺口侧强制执行的 reason/owner/expires 纪律自相矛盾：同一份脚本里，
# 契约缺口要求"无主无期的豁免非法"，而安全豁免却可以无声存在。
# 现改为与 FE_WAIVERS / BE_WAIVERS 完全相同的结构，并纳入 validate_waivers()。
PUBLIC_WRITE_ALLOW: dict[str, dict[str, str]] = {
    '/api/v1/auth/logout': {
        'reason': ('登出为幂等清理：即使无 token 也只能清掉一个已失效会话，'
                   '不构成任何状态变更或数据写入，无鉴权可接受'),
        'owner': '后端负责人 / internal/handler 鉴权与会话 owner',
        'expires': '2027-06-30',
    },
    '/api/v1/csp-report': {
        'reason': ('CSP report-uri 协议要求：浏览器上报违规时**不携带任何凭据**，'
                   '加鉴权中间件会让上报永远失败、可观测性直接失明。'
                   '补偿控制：① app.go 按 IP 限流 30/min（防 64KB 请求体日志洪水）；'
                   '② middleware.sanitizeForLog 净化并截断日志（防 log forging）。'
                   '豁免的是"鉴权"，不是"防护"'),
        'owner': '安全负责人 / CSP 与可观测性 owner',
        'expires': '2027-06-30',
    },
}


def scan_backend(root: str = ROOT) -> tuple[dict[str, set[str]], dict[str, list[str]], int]:
    """返回 (路由表, 路由 -> 中间件能力标签, 扫描到的 .go 文件数)。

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
    scanned = 0

    for path in walk(os.path.join(root, 'backend'), ('.go',)):
        if path.endswith('_test.go'):
            continue
        scanned += 1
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
    return table, chains, scanned


def check_authz(chains: dict[str, list[str]]) -> list[str]:
    """对中间件链做规则断言，返回违规描述列表。

    这些是**安全**发现，不进配额预算：见 evaluate() 中「AUTHZ 不受配额保护」。
    """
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


def validate_public_write_allow() -> list[str]:
    """无鉴权公开写操作的豁免，必须与契约缺口豁免同等纪律。

    没有 reason/owner/expires 的安全豁免 = 永久忽略 = 门禁形同虚设。
    """
    bad: list[str] = []
    for path, meta in PUBLIC_WRITE_ALLOW.items():
        if not isinstance(meta, dict):
            bad.append('公开写豁免 %s 是裸路径（无 reason/owner/expires）—— 等于永久忽略' % path)
            continue
        for field in WAIVER_FIELDS:
            if not str(meta.get(field, '')).strip():
                bad.append('公开写豁免 %s 缺 %s（无理由/无主/无期的豁免等于永久忽略）' % (path, field))
        owner = str(meta.get('owner', '')).strip().lower()
        if owner in GENERIC_OWNERS:
            bad.append('公开写豁免 %s 的 owner 是无主体词 %r，必须写具体角色/责任人'
                       % (path, meta.get('owner')))
        expires = str(meta.get('expires', '')).strip()
        if not RX_ISO_DATE.match(expires):
            bad.append('公开写豁免 %s 的 expires %r 不是 YYYY-MM-DD' % (path, expires))
        elif expires < datetime.date.today().isoformat():
            bad.append('公开写豁免 %s 已于 %s 过期（续期或删除该豁免）' % (path, expires))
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


def scan_c_side(root: str = ROOT) -> tuple[set[str], int]:
    urls: set[str] = set()
    scanned = 0
    base = os.path.join(root, 'frontend-mini-program', 'src')
    for path in walk(base, ('.ts', '.js', '.vue')):
        if is_test_path(path):
            continue
        scanned += 1
        for m in RX_C_URL.finditer(read(path)):
            raw = m.group(1)
            if raw.startswith('/pages/'):  # 小程序页面路由，非 HTTP
                continue
            urls.add(norm(raw))
    return urls, scanned


def scan_admin_side(root: str = ROOT) -> tuple[set[str], collections.Counter, int]:
    urls: set[str] = set()
    prefixes: collections.Counter = collections.Counter()
    scanned = 0
    base = os.path.join(root, 'frontend-mini-component', 'src')
    for path in walk(base, ('.js', '.ts', '.vue')):
        if is_test_path(path):
            continue
        scanned += 1
        for m in RX_A_URL.finditer(read(path)):
            prefixes[m.group(1)] += 1
            urls.add(norm(m.group(3)))
    return urls, prefixes, scanned


# ---------------------------------------------------------------------------
# 分析与判定
# ---------------------------------------------------------------------------
def make_matcher(backend: dict[str, set[str]]):
    def match(url: str) -> str | None:
        """前端 URL 通常省略 /api/v1（由 baseURL 补），两种形态都试。"""
        for candidate in (url, norm(API_PREFIX + url)):
            if candidate in backend:
                return candidate
        return None
    return match


def analyze(root: str = ROOT) -> dict:
    """跑完整管线，返回结构化报告（不打印、不判负，便于自检复用）。"""
    backend, chains, go_files = scan_backend(root)
    fe_c, c_files = scan_c_side(root)
    fe_a, prefixes, a_files = scan_admin_side(root)
    match = make_matcher(backend)

    fe_total = len(fe_c) + len(fe_a)
    empty_reasons: list[str] = []
    if go_files == 0:
        empty_reasons.append('后端扫描到 0 个 .go 文件')
    if not backend:
        empty_reasons.append('后端解析出 0 条路由')
    if c_files == 0:
        empty_reasons.append('C 端 frontend-mini-program/src 扫描到 0 个源文件')
    if a_files == 0:
        empty_reasons.append('管理后台 frontend-mini-component/src 扫描到 0 个源文件')
    if go_files and c_files and a_files and fe_total == 0:
        empty_reasons.append('前端扫描出 0 条 URL')

    sides: list[dict] = []
    for label, urls in (('C 端 frontend-mini-program', fe_c),
                        ('管理后台 frontend-mini-component', fe_a)):
        missing = sorted(u for u in urls if match(u) is None and u not in FE_WAIVERS)
        waived = sorted(u for u in urls if match(u) is None and u in FE_WAIVERS)
        sides.append({'label': label, 'total': len(urls),
                      'missing': missing, 'waived': waived})

    used = {match(u) for u in list(fe_c) + list(fe_a)} - {None}
    orphans = sorted(k for k in backend if k not in used and k not in BE_WAIVERS)
    orphan_waived = sorted(k for k in backend if k not in used and k in BE_WAIVERS)

    return {
        'root': root,
        'backend': backend,
        'chains': chains,
        'prefixes': prefixes,
        'go_files': go_files,
        'c_files': c_files,
        'a_files': a_files,
        'sides': sides,
        'violations': sum(len(s['missing']) for s in sides),
        'waived': sum(len(s['waived']) for s in sides),
        'orphans': orphans,
        'orphan_waived': orphan_waived,
        'authz_bad': check_authz(chains),
        'empty_reasons': empty_reasons,
    }


def print_report(rep: dict, quiet: bool = False, out=sys.stdout) -> None:
    backend = rep['backend']
    _emit(out, '=' * 78)
    _emit(out, '前后端路由契约比对')
    _emit(out, '=' * 78)
    _emit(out, '后端注册路由（归一化骨架）: %d' % len(backend))
    _emit(out, '后端扫描 .go 文件数        : %d' % rep['go_files'])
    for side in rep['sides']:
        _emit(out, '%-26s: %d' % (side['label'], side['total']))
    _emit(out, '前端扫描源文件数           : C 端 %d / 后台 %d'
          % (rep['c_files'], rep['a_files']))
    _emit(out)
    _emit(out, '管理后台请求前缀分布（覆盖面自证，出现陌生前缀请先确认扫描器是否遗漏）:')
    for name, count in rep['prefixes'].most_common():
        _emit(out, '    %5d  %s.' % (count, name))

    if rep['empty_reasons']:
        _emit(out)
        _emit(out, '!' * 78)
        _emit(out, '空扫描告警 —— 扫描器什么都没扫到，结论不可用（禁止报绿）:')
        for reason in rep['empty_reasons']:
            _emit(out, '  [EMPTY] %s' % reason)
        _emit(out, '!' * 78)

    if not quiet:
        _emit(out)
        _emit(out, SEP)
        _emit(out, '后端全部注册路由')
        _emit(out, SEP)
        for key in sorted(backend):
            _emit(out, '  %-11s %s' % (','.join(sorted(backend[key])), key))

    for side in rep['sides']:
        _emit(out)
        _emit(out, SEP)
        _emit(out, '%s → 后端无对应路由: %d 条（另有 %d 条已白名单）'
              % (side['label'], len(side['missing']), len(side['waived'])))
        _emit(out, SEP)
        for u in side['missing']:
            _emit(out, '  [FAIL] %s' % u)
        for u in side['waived']:
            _emit(out, '  [WAIVED] %s' % u)

    _emit(out)
    _emit(out, SEP)
    _emit(out, '后端已注册但前端从未调用: %d 条（已白名单 %d 条）'
          % (len(rep['orphans']), len(rep['orphan_waived'])))
    _emit(out, SEP)
    for key in rep['orphans']:
        _emit(out, '  [WARN] %-11s %s'
              % (','.join(sorted(rep['backend'][key])), key))
    for key in rep['orphan_waived']:
        _emit(out, '  [WAIVED] %-11s %s'
              % (','.join(sorted(rep['backend'][key])), key))

    _emit(out)
    _emit(out, SEP)
    _emit(out, '鉴权覆盖面断言（凭据端点必须限流 / 写操作端点必须鉴权）: %d 条违规'
          % len(rep['authz_bad']))
    _emit(out, SEP)
    for item in rep['authz_bad']:
        _emit(out, '  [AUTHZ] %s' % item)
    if not rep['authz_bad']:
        _emit(out, '  全部通过。')


def print_gate_summary(rep: dict, strict: bool, max_contract_fail: int,
                       waiver_bad: list[str], out=sys.stdout) -> None:
    """打印配额报表 + 闸门结论。返回是否为 contract 类判负。"""
    violations = rep['violations']

    _emit(out)
    _emit(out, '=' * 78)
    _emit(out, '白名单台账（每条必须带 reason / owner / expires）')
    _emit(out, '=' * 78)
    _emit(out, 'FE 白名单条目数: %d    BE 白名单条目数: %d    合计: %d 条'
          % (len(FE_WAIVERS), len(BE_WAIVERS), len(FE_WAIVERS) + len(BE_WAIVERS)))
    _emit(out, '前端调用侧已命中白名单: %d 条    孤儿侧已白名单: %d 条'
          % (rep['waived'], len(rep['orphan_waived'])))
    for label, table in (('FE', FE_WAIVERS), ('BE', BE_WAIVERS)):
        for key, meta in sorted(table.items()):
            _emit(out, '  [%s] %-34s owner=%s expires=%s'
                  % (label, key, meta.get('owner', '?'), meta.get('expires', '?')))
    if waiver_bad:
        _emit(out, '  白名单元数据不合格 %d 条（判负）:' % len(waiver_bad))
        for item in waiver_bad:
            _emit(out, '    [WAIVER-BAD] %s' % item)
    else:
        _emit(out, '  白名单元数据全部合规。')

    _emit(out)
    _emit(out, '=' * 78)
    _emit(out, '棘轮配额闸门（ratchet budget gate）')
    _emit(out, '=' * 78)
    if max_contract_fail is None:
        _emit(out, '契约缺口配额   : 未设置（--strict 语义：>0 即判负）')
        remaining = 0
    else:
        remaining = max_contract_fail - violations
        _emit(out, '契约缺口配额   : 额度 %d，当前 %d，剩余 %d'
              % (max_contract_fail, violations, remaining))
        if remaining < 0:
            _emit(out, '                → 超出额度 %d 条，判负' % (-remaining))
        elif remaining > 0:
            _emit(out, '                → 额度未用满 %d 条，**请下调 ci.yml 的 '
                       'CONTRACT_FAIL_BUDGET 到此值**（棘轮只降不升）' % remaining)
        else:
            _emit(out, '                → 额度刚好用满，已无冗余')
    _emit(out, 'AUTHZ 违规     : %d 条 —— **不受配额保护**，存在即判负'
          % len(rep['authz_bad']))
    _emit(out, '孤儿路由       : %d 条 —— 仅告警，不阻断' % len(rep['orphans']))

    _emit(out)
    if violations:
        _emit(out, '契约缺口 %d 条 —— 前端在调用后端不存在的端点。' % violations)
    else:
        _emit(out, '无契约缺口。')
    if rep['orphans']:
        _emit(out, '孤儿路由 %d 条 —— 仅告警，不阻断（可能是功能未接入或纯攻击面）。'
              % len(rep['orphans']))
    if rep['empty_reasons']:
        _emit(out, '空扫描 %d 项 —— 扫描器未覆盖面，**按故障处理**（禁止报绿）。'
              % len(rep['empty_reasons']))


def evaluate(rep: dict, strict: bool, max_contract_fail: int | None,
             waiver_bad: list[str]) -> int:
    """判定退出码。优先级：空扫描 > AUTHZ > 白名单 > 契约配额。

    注意：AUTHZ 与空扫描都不进配额。预算可以买时间，买不到覆盖面和安全。
    """
    if rep['empty_reasons']:
        return EXIT_EMPTY
    if strict:
        # 安全类发现不受配额保护
        if rep['authz_bad']:
            return EXIT_AUTHZ
        if waiver_bad:
            return EXIT_WAIVER
        budget = 0 if max_contract_fail is None else max_contract_fail
        if rep['violations'] > budget:
            return EXIT_CONTRACT
    return EXIT_OK


# ---------------------------------------------------------------------------
# --self-test：扫描器自身三控制自检（正例 / 反例 / 空输入）
#   铁律：一条检查如果什么都扫不到必须报错；这里反过来证明它确实"能扫到"。
# ---------------------------------------------------------------------------
FIXTURE_BACKEND = '''package router

// self-test fixture：最小后端路由树
func Register(r *gin.Engine) {
	api := r.Group("/api/v1")
	{
		api.GET("/ping", handler.Ping)
		apix := api.Group("/self-test")
		{
			apix.GET("/echo", handler.Echo)
		}
	}
}
'''

FIXTURE_C_OK = '''// self-test fixture：C 端最小调用面（全部命中）
export const ping = () => request({ url: '/ping', method: 'GET' })
export const echo = () => request({ url: '/self-test/echo', method: 'GET' })
'''

FIXTURE_ADMIN_OK = '''// self-test fixture：后台最小调用面（全部命中）
export const ping = (params) => api.get('/ping', { params })
export const echo = (params) => api.get('/self-test/echo', { params })
'''

FIXTURE_C_GAP = FIXTURE_C_OK + '''
// self-test fixture：故意注入一条后端不存在的调用 —— 正例控制
export const ghost = () => request({ url: '/self-test/ghost', method: 'GET' })
'''


def _write_fixture(root: str, c_content: str, admin: bool = True) -> None:
    os.makedirs(os.path.join(root, 'backend'), exist_ok=True)
    with open(os.path.join(root, 'backend', 'route.go'), 'w',
              encoding='utf-8') as fh:
        fh.write(FIXTURE_BACKEND)
    c_dir = os.path.join(root, 'frontend-mini-program', 'src', 'api')
    os.makedirs(c_dir, exist_ok=True)
    with open(os.path.join(c_dir, 'index.ts'), 'w', encoding='utf-8') as fh:
        fh.write(c_content)
    if admin:
        a_dir = os.path.join(root, 'frontend-mini-component', 'src', 'api')
        os.makedirs(a_dir, exist_ok=True)
        with open(os.path.join(a_dir, 'index.js'), 'w', encoding='utf-8') as fh:
            fh.write(FIXTURE_ADMIN_OK)


def _run_isolated(root: str, **eval_kwargs) -> tuple[int, str]:
    buf = io.StringIO()
    rep = analyze(root)
    print_report(rep, quiet=True, out=buf)
    waiver_bad = validate_waivers() + validate_public_write_allow()
    print_gate_summary(rep, eval_kwargs.get('strict', True),
                       eval_kwargs.get('max_contract_fail'), waiver_bad, out=buf)
    code = evaluate(rep, eval_kwargs.get('strict', True),
                    eval_kwargs.get('max_contract_fail'), waiver_bad)
    return code, buf.getvalue()


def run_self_test(out=sys.stdout) -> int:
    """三控制自检：正例必须被抓到、反例不得误报、空输入必须报错。"""
    results: list[tuple[str, bool, str]] = []
    tmp = tempfile.mkdtemp(prefix='contract-audit-selftest-')
    try:
        # --- 控制 1：正例（must-fail）—— 注入一条不存在的端点，必须被检出 ---
        pos_root = os.path.join(tmp, 'positive')
        _write_fixture(pos_root, FIXTURE_C_GAP)
        code, text = _run_isolated(pos_root, strict=True, max_contract_fail=0)
        ok = code == EXIT_CONTRACT and '[FAIL] /self-test/ghost' in text
        results.append(('正例控制：注入 /self-test/ghost 必须报 FAIL',
                        ok, 'exit=%d' % code))

        # 正例控制附加语义：给足配额后缺口被放行，但 AUTHZ 依旧绝缘
        code_q, _ = _run_isolated(pos_root, strict=True, max_contract_fail=1)
        results.append(('配额控制：同一缺口在额度<=1 内被放行（说明配额真的生效）',
                        code_q == EXIT_OK, 'exit=%d' % code_q))

        # --- 控制 2：反例（must-pass）—— 完全匹配，不得误报 ---
        neg_root = os.path.join(tmp, 'negative')
        _write_fixture(neg_root, FIXTURE_C_OK)
        code, text = _run_isolated(neg_root, strict=True, max_contract_fail=0)
        ok = code == EXIT_OK and '[FAIL]' not in text
        results.append(('反例控制：完全匹配不得误报 FAIL',
                        ok, 'exit=%d' % code))
        # 反例副产品：两条路由都被调用 → 孤儿告警也应为 0
        rep = analyze(neg_root)
        results.append(('反例副产品：无孤儿路由误报',
                        len(rep['orphans']) == 0, 'orphans=%d' % len(rep['orphans'])))

        # --- 控制 3：空输入（must-error）—— 禁止"空扫描通过" ---
        empty_root = os.path.join(tmp, 'empty')
        os.makedirs(empty_root, exist_ok=True)
        code, text = _run_isolated(empty_root, strict=True, max_contract_fail=0)
        ok = code == EXIT_EMPTY and '[EMPTY]' in text
        results.append(('空输入控制：0 文件 / 0 路由必须 exit %d 并报错' % EXIT_EMPTY,
                        ok, 'exit=%d' % code))

        # 空输入副控制：给再大的配额也不能把空扫描买成绿
        code_q, _ = _run_isolated(empty_root, strict=True, max_contract_fail=9999)
        results.append(('空输入控制副产品：配额再大也不能把空扫描买成绿',
                        code_q == EXIT_EMPTY, 'exit=%d' % code_q))

        # --- 控制 4：AUTHZ 不受配额保护 ---
        authz_root = os.path.join(tmp, 'authz')
        _write_fixture(authz_root, FIXTURE_C_OK)
        os.remove(os.path.join(authz_root, 'backend', 'route.go'))
        with open(os.path.join(authz_root, 'backend', 'route.go'), 'w',
                  encoding='utf-8') as fh:
            fh.write(FIXTURE_BACKEND + '''
func RegisterOpen(r *gin.Engine) {
	api := r.Group("/api/v1")
	{
		api.POST("/open/ghost-write", handler.GhostWrite)
	}
}
''')
        for budget in (0, 50, 9999):
            code, text = _run_isolated(authz_root, strict=True,
                                       max_contract_fail=budget)
            results.append((' AUTHZ 绝缘控制：免鉴权写操作在额度=%d 下仍判负' % budget,
                            code == EXIT_AUTHZ and '[AUTHZ]' in text,
                            'exit=%d' % code))

        # --- 控制 5：白名单元数据缺失必须判负（直接验函数，无需临时仓）---
        saved = dict(FE_WAIVERS)
        try:
            FE_WAIVERS.clear()
            FE_WAIVERS[':p/ghost-waiver'] = {'reason': '自检占位', 'owner': '团队'}
            bad = validate_waivers(today='2026-01-01')
            code_block = evaluate(
                {'empty_reasons': [], 'authz_bad': [], 'violations': 0,
                 'orphans': [], 'orphan_waived': [], 'waived': 0},
                strict=True, max_contract_fail=0, waiver_bad=bad)
            results.append(('白名单控制：缺 expires + owner 写"团队"必须判负',
                            code_block == EXIT_WAIVER and len(bad) >= 2,
                            'bad=%d exit=%d' % (len(bad), code_block)))
        finally:
            FE_WAIVERS.clear()
            FE_WAIVERS.update(saved)

        # --- 控制 6：安全豁免（无鉴权公开写）必须同样受 reason/owner/expires 纪律 ---
        # 背景：PUBLIC_WRITE_ALLOW 曾是一个裸 set，任何路径加进去就永久豁免，
        # 且不受 validate_waivers 覆盖 —— 同一份脚本里对契约缺口严格、对安全
        # 豁免放水。本控制锁住"安全豁免不得比契约豁免更松"。
        saved_pub = dict(PUBLIC_WRITE_ALLOW)
        try:
            PUBLIC_WRITE_ALLOW.clear()
            PUBLIC_WRITE_ALLOW['/api/v1/ghost-public-write'] = {
                'reason': '自检占位', 'owner': '团队',
            }
            bad_pub = validate_public_write_allow()
            ok_pub = (any('缺 expires' in b for b in bad_pub)
                      and any('无主体词' in b for b in bad_pub))
            results.append(('安全豁免控制：裸/无主/无期的安全豁免必须判负',
                            ok_pub, 'bad=%d' % len(bad_pub)))

            # 合格的安全豁免不得被判负（反例：不能矫枉过正把正常豁免也打掉）
            PUBLIC_WRITE_ALLOW.clear()
            PUBLIC_WRITE_ALLOW['/api/v1/ok-public-write'] = {
                'reason': '自检：理由充分',
                'owner': '安全负责人 / 自检 owner',
                'expires': '2099-12-31',
            }
            results.append(('安全豁免反例：字段齐全的安全豁免不得误判',
                            validate_public_write_allow() == [], 'bad=0 期望'))
        finally:
            PUBLIC_WRITE_ALLOW.clear()
            PUBLIC_WRITE_ALLOW.update(saved_pub)
    finally:
        # 自检造的临时文件必须自己清理干净
        shutil.rmtree(tmp, ignore_errors=True)
        if os.path.exists(tmp):  # pragma: no cover
            _emit(out, '  [SELFTEST-ERROR] 临时目录未清理: %s' % tmp)

    _emit(out, '=' * 78)
    _emit(out, 'audit_contract.py 自检（三控制 + 配额/AUTHZ 绝缘）')
    _emit(out, '=' * 78)
    failed = 0
    for name, ok, detail in results:
        _emit(out, '  [%s] %s  (%s)' % ('PASS' if ok else 'FAIL', name, detail))
        if not ok:
            failed += 1
    _emit(out, '-' * 78)
    _emit(out, '合计 %d 项控制，失败 %d 项。' % (len(results), failed))
    if failed:
        _emit(out, '自检未通过 —— 扫描器本身不可信，不得据此放行 CI。')
        return EXIT_CONTRACT
    _emit(out, '自检全部通过：扫描器能抓到该抓的（正例）、不误报（反例）、'
               '且空输入会报错。')
    return EXIT_OK


# ---------------------------------------------------------------------------
def nonneg_int(value: str) -> int:
    n = int(value)
    if n < 0:
        raise argparse.ArgumentTypeError('配额不能为负数: %s' % value)
    return n


def main() -> int:
    parser = argparse.ArgumentParser(
        description='前后端路由契约比对 + 棘轮配额闸门',
        epilog='退出码: 0 通过 / 1 契约超配额 / 2 空扫描 / 3 AUTHZ / 4 白名单不合规')
    parser.add_argument('--strict', action='store_true',
                        help='CI 模式：缺口超配额或存在 AUTHZ 违规时非零退出')
    parser.add_argument('--max-contract-fail', type=nonneg_int, default=None,
                        metavar='N',
                        help='契约缺口配额：>N 才因契约缺口判负；N 以内打印剩余额度。'
                             '⚠️ AUTHZ 违规不受此配额保护')
    parser.add_argument('--quiet', action='store_true', help='只打印缺口，不打印全量清单')
    parser.add_argument('--self-test', action='store_true',
                        help='扫描器自检（正例/反例/空输入三控制 + 配额/AUTHZ 绝缘）')
    args = parser.parse_args()

    if args.self_test:
        return run_self_test()

    if not args.strict and args.max_contract_fail is not None:
        print('提示: --max-contract-fail 仅在 --strict 下生效（当前为报告模式）。',
              file=sys.stderr)

    # 白名单元数据先校验：非法的白名单会污染后续所有计数口径
    # 安全豁免（无鉴权公开写）与契约豁免同等纪律，一并校验
    waiver_bad = validate_waivers() + validate_public_write_allow()

    rep = analyze(ROOT)
    print_report(rep, quiet=args.quiet)
    print_gate_summary(rep, args.strict, args.max_contract_fail, waiver_bad)

    return evaluate(rep, args.strict, args.max_contract_fail, waiver_bad)


if __name__ == '__main__':
    sys.exit(main())
