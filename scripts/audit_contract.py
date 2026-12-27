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
EXIT_ORPHAN = 5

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
# 孤儿路由三分法（orphan triage）
#
# 问题：以前只有「孤儿路由 N 条」一个数，94 条里混着三种完全不同的东西——
#   ① 开放平台/探针端点：本来就该只给机器和第三方调，永远不会有前端 UI；
#   ② 业务端点：后端先行、UI 还没接，是**真实待办**；
#   ③ 谁也不认识的端点：新加的、没人用、也没人表态。
# 混在一起数，这个数字只会越来越大、越来越没人看，最后连告警都失效。
#
# 现在按前缀规则归类：external（对外/系统）/ ui_pending（后台待接 UI）。
# 规则未覆盖到的就是 unclassified —— **未归类即判负**：新加的后端端点必须当场
# 表态「它是对外的，还是欠一个 UI」，不允许无声堆积。
#
# 与 BE_WAIVERS 的分工：BE_WAIVERS 是单条豁免（逐条写清为什么这一条合理）；
# 这里是按前缀的成组归类（一个域几十条，逐条写没有信息增量）。先查 BE_WAIVERS。
# ---------------------------------------------------------------------------
ORPHAN_ROLES = ('external', 'ui_pending')

ORPHAN_CLASSES: list[dict] = [
    {
        'pattern': r'^/api/v1/open/',
        'role': 'external',
        'domain': '开放平台对外 API',
        'reason': ('开放平台面：供第三方系统 / 碳普惠平台 / 外部核验方直接调用，'
                   '本端不消费自己的开放 API（链路核验走 C 端页面）'),
        'owner': '开放平台负责人 /api/v1/open owner',
        'expires': '2027-06-30',
    },
    {
        'pattern': r'^/metrics$',
        'role': 'external',
        'domain': '运维可观测性',
        'reason': 'Prometheus 抓取端点：由监控系统消费，不是业务端点',
        'owner': '运维负责人 / 可观测性与探针 owner',
        'expires': '2027-06-30',
    },
    {
        'pattern': r'^/api/v1/csp-report$',
        'role': 'external',
        'domain': '安全管理',
        'reason': 'CSP 违规上报入口：由浏览器按 report-uri 协议投递，无前端调用方',
        'owner': '安全负责人 / CSP 与可观测性 owner',
        'expires': '2027-06-30',
    },
    {
        'pattern': r'^/api/v1/admin/saas/',
        'role': 'ui_pending',
        'domain': 'SaaS 多租户商业化',
        'reason': ('租户/套餐/订阅/账单/伙伴 全套后端已就绪，后台一个页面都没接。'
                   '属商业化变现线，优先级低于主链；接 UI 前先做产品决策'
                   '（这一版是否对外售卖能力）'),
        'owner': '产品负责人 / SaaS 商业化线 owner',
        'expires': '2027-06-30',
    },
    {
        'pattern': r'^/api/v1/admin/erp/',
        'role': 'ui_pending',
        'domain': 'ERP 供应链集成',
        'reason': ('ERP 配置 / 拉取 / 同步 / 历史 已实现，后台无配置页。'
                   '当前没有真实 ERP 对接方，接了也没人配；等首个合作方落地再接'),
        'owner': '后端负责人 / 集成与同步 owner',
        'expires': '2027-06-30',
    },
    {
        'pattern': r'^/api/v1/admin/competition/',
        'role': 'ui_pending',
        'domain': '赛事申报材料',
        'reason': ('路演稿、证据包、覆盖矩阵、对账表等**一次性申报材料导出**，'
                   '按需 GET 即可拿到文件，做后台页面没有复用价值'),
        'owner': '产品负责人 / 赛事与对外材料 owner',
        'expires': '2027-06-30',
    },
    {
        'pattern': (r'^/api/v1/admin/(bom|boms|compositions|suppliers|supplier-stats|'
                    r'templates|validation-rules|batch-passports|data-requests|'
                    r'data-submissions|share-tokens|audit-logs|carbon-coefficients|'
                    r'carbon-hub)'),
        'role': 'ui_pending',
        'domain': '产业协同 / 数字护照数据',
        'reason': ('BOM 结构、供应商与质量分、模板与校验规则、批次护照、数据请求/提交、'
                   '共享令牌、审计日志、碳系数与碳枢纽 —— 都是 B 端客户才用得上的重后台，'
                   '属 DPP 数据采集层，主链跑通后再按域逐个接'),
        'owner': '后端负责人 / DPP 与产业协同 owner',
        'expires': '2027-06-30',
    },
    {
        'pattern': (r'^/api/v1/(planets/|tasks/|share/carbon/|'
                    r'carbon/methodology$|saas/validate-key$)'),
        'role': 'ui_pending',
        'domain': 'C 端未接',
        'reason': ('C 端已知缺口：星球进度、任务进度续报、碳分享落地页、碳方法论说明页、'
                   'SaaS key 校验。其中任务进度与星球进度属游戏化延展，'
                   '碳方法论与分享页属内容补全，按产品排期接入'),
        'owner': '产品负责人 / C 端体验 owner',
        'expires': '2027-06-30',
    },
]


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


def validate_orphan_rules(today: str | None = None) -> list[str]:
    """孤儿归类规则自身的完整性：字段齐、owner 具体、未过期、角色合法。

    另外要求 rules 能编译。正则写错会让「未归类」凭空变多，看起来像产品问题，
    实际是门禁自己坏了 —— 所以规则本身也要被检查。
    """
    today = today or datetime.date.today().isoformat()
    bad: list[str] = []
    for idx, rule in enumerate(ORPHAN_CLASSES):
        label = '孤儿归类规则 #%d %s' % (idx + 1, rule.get('pattern', '<缺 pattern>'))
        if rule.get('role') not in ORPHAN_ROLES:
            bad.append('%s 的 role=%r 不合法（只允许 %s）'
                       % (label, rule.get('role'), ' / '.join(ORPHAN_ROLES)))
        for field in WAIVER_FIELDS + ('domain',):
            if not str(rule.get(field, '')).strip():
                bad.append('%s 缺 %s' % (label, field))
        owner = str(rule.get('owner', '')).strip().lower()
        if owner in GENERIC_OWNERS:
            bad.append('%s 的 owner 是无主体词 %r' % (label, rule.get('owner', '')))
        expires = str(rule.get('expires', '')).strip()
        if not RX_ISO_DATE.match(expires):
            bad.append('%s 的 expires %r 不是 YYYY-MM-DD' % (label, expires))
        elif expires < today:
            bad.append('%s 已于 %s 过期（续期或删除该规则）' % (label, expires))
        try:
            re.compile(rule.get('pattern', ''))
        except re.error as exc:
            bad.append('%s 的正则编译失败：%s' % (label, exc))
    return bad


def classify_orphans(orphans: list[str]) -> tuple[list[dict], list[str], list[str]]:
    """把孤儿路由按前缀规则归类。

    返回 (归类明细, 未归类列表, 零匹配的规则 pattern 列表)。
    规则顺序即优先级：先匹配者胜（越具体的前缀写在前面）。
    """
    compiled = [(re.compile(r['pattern']), r) for r in ORPHAN_CLASSES]
    hits = {r['pattern']: 0 for r in ORPHAN_CLASSES}
    classified: list[dict] = []
    unclassified: list[str] = []
    for key in orphans:
        for rx, rule in compiled:
            if rx.search(key):
                hits[rule['pattern']] += 1
                classified.append({'key': key, 'role': rule['role'],
                                   'domain': rule['domain']})
                break
        else:
            unclassified.append(key)
    dead = [p for p, n in hits.items() if n == 0]
    return classified, unclassified, dead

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
    triaged, orphan_unclassified, orphan_rules_dead = classify_orphans(orphans)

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
        'orphan_triaged': triaged,
        'orphan_unclassified': orphan_unclassified,
        'orphan_rules_dead': orphan_rules_dead,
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
    _emit(out, '后端已注册但前端从未调用: %d 条（已单条豁免 %d 条）'
          % (len(rep['orphans']), len(rep['orphan_waived'])))
    by_role = collections.defaultdict(list)
    for item in rep['orphan_triaged']:
        by_role[item['role']].append(item)
    for role, desc in (('external', '对外/系统端点（本端不该有 UI）'),
                       ('ui_pending', '业务端点（后端先行、UI 未接）')):
        items = by_role.get(role, [])
        _emit(out, '  %s: %d 条' % (desc, len(items)))
        by_domain = collections.defaultdict(list)
        for item in items:
            by_domain[item['domain']].append(item['key'])
        for domain, keys in sorted(by_domain.items(), key=lambda kv: -len(kv[1])):
            _emit(out, '    - %-24s %2d 条' % (domain, len(keys)))
            for key in keys:
                _emit(out, '        [%s] %-11s %s'
                      % ('EXT' if role == 'external' else 'TODO',
                         ','.join(sorted(rep['backend'][key])), key))
    if rep['orphan_unclassified']:
        _emit(out, '  未归类: %d 条 —— **判负**（新端点必须表态：对外 or 欠一个 UI）'
              % len(rep['orphan_unclassified']))
        for key in rep['orphan_unclassified']:
            _emit(out, '    [UNCLASSIFIED] %-11s %s'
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
    ext = sum(1 for i in rep['orphan_triaged'] if i['role'] == 'external')
    pend = sum(1 for i in rep['orphan_triaged'] if i['role'] == 'ui_pending')
    _emit(out, '孤儿路由       : %d 条 = 对外/系统 %d（正常）+ 待接 UI %d（存量）+ '
                '未归类 %d（判负）'
          % (len(rep['orphans']), ext, pend, len(rep['orphan_unclassified'])))

    _emit(out)
    if violations:
        _emit(out, '契约缺口 %d 条 —— 前端在调用后端不存在的端点。' % violations)
    else:
        _emit(out, '无契约缺口。')
    if rep['orphan_unclassified']:
        _emit(out, '未归类孤儿 %d 条 —— **判负**：新端点必须在 ORPHAN_CLASSES 表态'
                   '（对外 / 欠一个 UI），不允许无声堆积。'
              % len(rep['orphan_unclassified']))
    elif rep['orphans']:
        _emit(out, '孤儿路由 %d 条全部已归类：对外/系统 %d 条本就不该有前端 UI，'
                   '待接 UI %d 条属后端先行的存量。'
              % (len(rep['orphans']), ext, pend))
    if rep['empty_reasons']:
        _emit(out, '空扫描 %d 项 —— 扫描器未覆盖面，**按故障处理**（禁止报绿）。'
              % len(rep['empty_reasons']))


def evaluate(rep: dict, strict: bool, max_contract_fail: int | None,
             waiver_bad: list[str]) -> int:
    """判定退出码。优先级：空扫描 > AUTHZ > 白名单 > 未归类孤儿 > 契约配额。

    注意：AUTHZ 与空扫描都不进配额。预算可以买时间，买不到覆盖面和安全。
    未归类孤儿也不进配额：它要求的是「表态」，不是「消灭」。
    """
    if rep['empty_reasons']:
        return EXIT_EMPTY
    if strict:
        # 安全类发现不受配额保护
        if rep['authz_bad']:
            return EXIT_AUTHZ
        if waiver_bad:
            return EXIT_WAIVER
        if rep['orphan_unclassified']:
            return EXIT_ORPHAN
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


def _meta_bad(rep: dict, repo_root: bool = True) -> list[str]:
    """白名单 + 公开写豁免 + 孤儿归类规则 + 零匹配规则，四类元数据一并校验。

    repo_root=False 用于 --self-test 的隔离夹具：那里只有 /ping 与 /self-test/echo
    两条 fixture 路由、且都被前端调用了，因此**必然**零孤儿、ORPHAN_CLASSES 里的
    每条规则都必然零匹配。若在那里也判「规则零匹配」，自检会把「夹具里没有真实
    业务路由」误判成「规则写错了」，自检本身先红——这是自伤，不是发现问题。
    """
    bad = (validate_waivers() + validate_public_write_allow()
           + validate_orphan_rules())
    if repo_root:
        for pattern in rep.get('orphan_rules_dead', []):
            bad.append('孤儿归类规则 %r 零匹配：前端已接上、或路由已删除 —— '
                       '请删除/收窄该规则（规则留着只会让归类表骗人）' % pattern)
    return bad


def _run_isolated(root: str, **eval_kwargs) -> tuple[int, str]:
    buf = io.StringIO()
    rep = analyze(root)
    print_report(rep, quiet=True, out=buf)
    waiver_bad = _meta_bad(rep, repo_root=False)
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
                 'orphans': [], 'orphan_waived': [], 'waived': 0,
                 'orphan_triaged': [], 'orphan_unclassified': [],
                 'orphan_rules_dead': []},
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

        # --- 控制 7：孤儿三分法 —— 未归类即便配额无限也必须判负 ---
        # 语义是「表态」不是「消灭」：给再多配额也买不到免于归类的权利。
        tri_base = {'empty_reasons': [], 'authz_bad': [], 'violations': 0,
                    'orphans': ['/api/v1/ghost-orphan'],
                    'orphan_waived': [], 'waived': 0,
                    'orphan_triaged': [], 'orphan_rules_dead': []}
        for budget in (0, 9999):
            code_un = evaluate(
                dict(tri_base, orphan_unclassified=['/api/v1/ghost-orphan']),
                strict=True, max_contract_fail=budget, waiver_bad=[])
            results.append((' 孤儿未归类控制：额度=%d 下仍判负' % budget,
                            code_un == EXIT_ORPHAN, 'exit=%d' % code_un))

        # 归类齐全时不得误判（反例）：external + ui_pending 各一条
        code_tri = evaluate(
            dict(tri_base,
                 orphan_triaged=[{'key': '/api/v1/ghost-orphan',
                                  'role': 'ui_pending', 'domain': '自检'}],
                 orphan_unclassified=[]),
            strict=True, max_contract_fail=0, waiver_bad=[])
        results.append(('孤儿归类反例：全部归类后不判负（仅存量告警）',
                        code_tri == EXIT_OK, 'exit=%d' % code_tri))

        # 规则零匹配必须判负：规则留下的「假归类」比不归类更危险
        bad_dead = _meta_bad({'orphan_rules_dead': ['^/api/v1/ghost-domain/']})
        results.append((' 孤儿规则零匹配控制：规则死掉必须判负',
                        any('零匹配' in b for b in bad_dead),
                        'bad=%d' % len(bad_dead)))

        # 规则元数据纪律：role 非法 / 缺 domain / 正则写坏，三种都要抓
        saved_rules = [dict(r) for r in ORPHAN_CLASSES]
        try:
            ORPHAN_CLASSES.clear()
            ORPHAN_CLASSES.append({
                'pattern': '^(unclosed',
                'role': 'not_a_role',
                'domain': '',
                'reason': '自检占位',
                'owner': '团队',
                'expires': '2020-01-01',
            })
            bad_rules = ' | '.join(validate_orphan_rules())
            ok_rules = ('role' in bad_rules and 'domain' in bad_rules
                        and '无主体词' in bad_rules and '正则编译失败' in bad_rules
                        and '过期' in bad_rules)
            results.append((' 孤儿规则元数据控制：role/domain/owner/expires/正则 五项',
                            ok_rules, 'bad=%d' % len(bad_rules.split(' | '))))
        finally:
            ORPHAN_CLASSES.clear()
            ORPHAN_CLASSES.extend(saved_rules)
    finally:
        # 自检造的临时文件必须自己清理干净
        shutil.rmtree(tmp, ignore_errors=True)
        if os.path.exists(tmp):  # pragma: no cover
            _emit(out, '  [SELFTEST-ERROR] 临时目录未清理: %s' % tmp)

    _emit(out, '=' * 78)
    _emit(out, 'audit_contract.py 自检（三控制 + 配额/AUTHZ 绝缘 + 孤儿三分法）')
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
    # 安全豁免（无鉴权公开写）、孤儿归类规则与契约豁免同等纪律，一并校验
    rep = analyze(ROOT)
    waiver_bad = _meta_bad(rep)

    print_report(rep, quiet=args.quiet)
    print_gate_summary(rep, args.strict, args.max_contract_fail, waiver_bad)

    return evaluate(rep, args.strict, args.max_contract_fail, waiver_bad)


if __name__ == '__main__':
    sys.exit(main())
