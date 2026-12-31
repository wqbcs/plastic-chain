#!/usr/bin/env node
// 塑链 C 端体验站：托管 dist，并只实现「体验链路」需要的四个接口。
//
// 为什么仓库里要有这个东西：每次给人看 /map-nearby，都得先有一份能返回
// recovery-points/near 的服务；真实后端要连 MySQL 与登录态，本机库没初始化时
// 整条链路是空的。以前这个服务器写在 %TEMP% 里，换台机器就没了 —— 于是「体验链接」
// 变成一次性的手工活。把它收进仓库，任何人都能一条命令复现同一份可点的站点。
//
// 它只做四件事（其余 /api/* 一律回空信封，静态资源回落到 index.html 以支持前端路由）：
//   GET  /api/v1/recovery-points/near   按传入坐标算直线距离并升序（--unauth 时回 401）
//   POST /api/v1/auth/refresh           发一个假 token，让未登录也能进受保护页面
//   POST /api/v1/recycling-orders/submit 按 DispatchService.recommendAll 同口径派单
//   静态文件                              dist 里的产物
//
// 明确边界：这是**开发/演示**用的假后端，不是生产实现。它不校验 token、不落库、
// 不实现幂等与限流；任何与真实后端的差异都以后端为准。
//
// 用法：
//   node tools/demo-server.mjs --dist=frontend-mini-program/dist
//   node tools/demo-server.mjs --dist=... --port=8100 --unauth
//   node tools/demo-server.mjs --selftest        # 起临时端口自检三条接口后退出
import { createServer } from 'node:http'
import { gzipSync } from 'node:zlib'
import { readFile, readdir, stat } from 'node:fs/promises'
import { readFileSync, appendFileSync, existsSync } from 'node:fs'
import { join, extname, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createHash } from 'node:crypto'
import { tmpdir } from 'node:os'
import { sealRecord, buildEnvelope, sha256Hex, sealPassport } from './dpp-seal.mjs'
import { buildJwks, signPassport, verifyOffline, signableFields, loadDemoKey, JWKS_PATH, SIG_ALGO } from './dpp-sign.mjs'

const HERE = dirname(fileURLToPath(import.meta.url))
const args = new Map(
  process.argv.slice(2).map((a) => {
    const [k, v = 'true'] = a.replace(/^--/, '').split('=')
    return [k, v]
  }),
)

const DIST = args.get('dist') || join(HERE, '..', 'frontend-mini-program', 'dist')
const PORT = Number(args.get('port') || process.env.SL_PORT || 8099)
const UNAUTH = args.get('unauth') === 'true' || process.env.SL_UNAUTH === '1'
const SELFTEST = args.get('selftest') === 'true'
// 弱网模拟：服务端注入延迟与带宽，用于量「页面能看见 → 点位出来」这段真实等待。
// 为什么在这里做而不在浏览器做：浏览器侧的网络节流要走 CDP
// Network.emulateNetworkConditions，本机浏览器通道不支持（UNSUPPORTED_CAPABILITY）；
// 而服务端节流对任何浏览器都生效、数字可复现、也不受本机是否装了 DevTools 影响。
// 它模拟的是「首屏资源 + 接口都慢」的合成场景，够用来做回归对比，不等同于真实 4G 波形。
// --no-gzip：故意回到「不压缩」的老形态，用来复现最坏情况的首屏数字（不是默认行为）。
  const NO_GZIP = args.has('no-gzip') || process.env.SL_NO_GZIP === '1'
  const LATENCY_MS = Number(args.get('latency') || process.env.SL_LATENCY || 0)
const BANDWIDTH_KBPS = Number(args.get('bandwidth') || process.env.SL_BANDWIDTH || 0)
// 篡改演示：启动时改掉某个批次的碳足迹、**不重算印章**，于是验证侧必然失败。
// 这一条是「验证不是摆设」的唯一证据 —— 没有它，页面上的绿色对勾无法被质疑。
const TAMPER = args.get('tamper') || process.env.SL_TAMPER || ''

// 会被 gzip 的扩展名（文本类）。和下面的 MIME 清单是配套的两张表，改一处要看另一处。
const COMPRESSIBLE = new Set(['.html', '.js', '.mjs', '.css', '.json', '.svg', '.txt', '.map'])
const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.map': 'application/json; charset=utf-8',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.svg': 'image/svg+xml',
  '.webp': 'image/webp',
  '.ico': 'image/x-icon',
  '.woff': 'font/woff',
  '.woff2': 'font/woff2',
  '.ttf': 'font/ttf',
}

const CORS = {
  'Access-Control-Allow-Origin': '*',
  'Access-Control-Allow-Methods': 'GET,POST,OPTIONS',
  'Access-Control-Allow-Headers': '*',
}

const FIXTURE = JSON.parse(readFileSync(join(HERE, 'demo-fixtures', 'recovery-points.json'), 'utf8'))
const PASSPORTS = JSON.parse(readFileSync(join(HERE, 'demo-fixtures', 'passports.json'), 'utf8')).passports

// 护照展示链路：fixture 里只存原始字段，印章在启动时按 certseal 同口径现算。
// 这样「验证通过」是真算出来的，不是写死的 true —— 演示页最不能出的问题就是假绿。
const SEALED = PASSPORTS.map((p) => ({ ...p, ...sealRecord(p) }))

/**
 * 签发时的公开字段快照（对外签名签的就是这份）。
 *
 * 为什么不能「拿当前记录去签」：篡改演示改的是库里的那一行，若签名对**改后**的内容
 * 现签一次，就等于帮着改库的人补了个签 —— 离线验签会报「有效」，用户看到的两个结论
 * 互相打架。快照在 tamper 之前冻结，于是「改一个字节」会让 HMAC 与对外签名同时失败。
 */
const SIGN_SNAPSHOT = new Map(
  SEALED.map((p) => [p.batch_no, JSON.stringify(passportSignableFields(passportView(p)))]),
)

/**
 * 历史护照：签发时对外签名还没上线，所以它**本来就没有**对外签名。
 *
 * 为什么要专门留一份这样的数据：页面上有一句「仅平台可验（这份记录签发于双签上线前）」，
 * 若没有一份真数据走到那条分支，那句话就只是代码里的美好愿望 —— 本项目最忌的就是
 * 界面对未验证过的分支说死话。这条 fixture 让「没有签名也不冒充有签名」变成可点的事实。
 */
const LEGACY_BATCHES = new Set(['SL2025PPW004'])
const CERTS = JSON.parse(readFileSync(join(HERE, 'demo-fixtures', 'certificates.json'), 'utf8')).certificates
const TRACES = JSON.parse(readFileSync(join(HERE, 'demo-fixtures', 'trace.json'), 'utf8')).sources
const MALL_ITEMS = JSON.parse(readFileSync(join(HERE, 'demo-fixtures', 'exchange-items.json'), 'utf8')).items
const PLANETS = JSON.parse(readFileSync(join(HERE, 'demo-fixtures', 'planets.json'), 'utf8'))

/**
 * 星球解锁状态：解锁判定只来自 current_carbon_kg 与门槛的比较。
 * 不写死 is_unlocked —— 写死就等于让页面显示「碳足迹 0，解锁了 5 个星球」，
 * 那是最容易被一眼看穿的假数据。
 */
function handlePlanets() {
  const kg = Number(PLANETS.current_carbon_kg) || 0
  const sorted = [...PLANETS.planets].sort((a, b) => a.order - b.order)
  const planets = sorted.map((p) => ({
    ...p,
    is_unlocked: kg >= p.unlock_carbon_kg,
  }))
  const unlocked = planets.filter((p) => p.is_unlocked)
  const nextPlanet = planets.find((p) => !p.is_unlocked) || null
  return {
    user_id: 1,
    planets,
    // 解锁状态就是按这个数算的，一起返回：前端进度条读它就不会和星球灯态打架。
    current_carbon_kg: kg,
    current_planet: unlocked.length ? unlocked[unlocked.length - 1].code : '',
    next_planet_kg: nextPlanet ? nextPlanet.unlock_carbon_kg : kg,
    total_unlocked: unlocked.length,
  }
}

// 与 backend/internal/model.DeriveStockStatus 同一口径：>10 充足、1-10 紧张、<=0 售罄。
// 抄一份规则而不抄数字：前端/体验站各自猜阈值，迟早出现两套「库存紧张」的定义。
const LOW_STOCK_THRESHOLD = 10
function deriveStockStatus(stock) {
  if (stock <= 0) return 'out_of_stock'
  if (stock <= LOW_STOCK_THRESHOLD) return 'low'
  return 'sufficient'
}

// 篡改演示：改字段、保留原印章。真实世界里这就是「有数据库写权限的人改了一行」。
if (TAMPER) {
  for (const p of SEALED) {
    if (p.batch_no === TAMPER) p.carbon_footprint_kg = round4(p.carbon_footprint_kg * 3)
  }
}

function round4(v) {
  return Math.round(v * 10000) / 10000
}

/**
 * 访问日志（只在 SL_DEBUG=1 时开）。
 *
 * 起因：溯源页在体验站里加载即报错，但浏览器网络面板看不出前端到底请求了什么、
 * 落到哪个分支——服务端把请求路径与最终状态写进一行日志，比在页面里猜快得多。
 * 默认关闭：不写盘、不留垃圾。
 */
const DEBUG_LOG = process.env.SL_DEBUG
  ? join(tmpdir(), 'sl-demo-access.log')
  : ''

function accessLog(method, pathname, status) {
  if (!DEBUG_LOG) return
  try {
    appendFileSync(DEBUG_LOG, `${new Date().toISOString()} ${method} ${pathname} -> ${status}\n`)
  } catch {
    // 日志失败不能影响响应
  }
}

/** 把 fixture 里的 cleared_hours_ago 换成相对当前时间的时间戳，避免时间越跑越旧 */
function pointsNow() {
  return FIXTURE.points.map(({ cleared_hours_ago, ...p }) => ({
    ...p,
    last_cleared_at: new Date(Date.now() - cleared_hours_ago * 3600 * 1000).toISOString(),
    cleared_days_ago: Math.floor(cleared_hours_ago / 24),
  }))
}

async function json(res, code, body) {
  const buf = Buffer.from(JSON.stringify(body))
  res.writeHead(code, { 'Content-Type': MIME['.json'], ...CORS })
  await pacedWrite(res, buf)
}

function readBody(req) {
  return new Promise((resolve) => {
    let raw = ''
    req.on('data', (c) => (raw += c))
    req.on('end', () => {
      try {
        resolve(raw ? JSON.parse(raw) : {})
      } catch {
        resolve({})
      }
    })
  })
}

function haversine(lat1, lng1, lat2, lng2) {
  const R = 6371000
  const rad = (x) => (x * Math.PI) / 180
  const dLat = rad(lat2 - lat1)
  const dLng = rad(lng2 - lng1)
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(rad(lat1)) * Math.cos(rad(lat2)) * Math.sin(dLng / 2) ** 2
  return 2 * R * Math.asin(Math.sqrt(h))
}

function validOrigin(lat, lng) {
  return Number.isFinite(lat) && Number.isFinite(lng) && !(lat === 0 && lng === 0)
}

function handleNear(url) {
  if (UNAUTH) {
    // 真实后端把 /recovery-points/near 放在鉴权组里，匿名必然 401；
    // 这里复现这一态，用来验收前端「需要登录」提示，而不是当正式行为。
    return { code: 401, body: { code: 401, message: 'unauthorized', data: null } }
  }
  const lat = Number(url.searchParams.get('lat'))
  const lng = Number(url.searchParams.get('lng'))
  const has = validOrigin(lat, lng)
  const limit = Number(url.searchParams.get('limit')) || 20
  let points = pointsNow().map((p) => ({
    ...p,
    distance_m: has ? Math.round(haversine(lat, lng, p.lat, p.lng)) : null,
  }))
  if (has) points.sort((a, b) => a.distance_m - b.distance_m)
  points = points.slice(0, limit)
  return {
    code: 200,
    body: {
      code: 0,
      message: 'ok',
      data: { origin: has ? { lat, lng } : null, points, count: points.length },
    },
  }
}

function handleSubmit(body) {
  const lat = Number(body.origin_lat)
  const lng = Number(body.origin_lng)
  const has = validOrigin(lat, lng)
  // 与 backend/internal/service/dispatch_service.go 的 recommendAll 同口径：
  // 只留 ACTIVE 且还有剩余容量、且接受该材质的点，再按距离升序。
  const material = String(body.material_type || '').toUpperCase()
  const candidates = pointsNow()
    .filter((p) => p.status === 'ACTIVE' && p.current_stock_kg < p.capacity_per_day_kg)
    .filter((p) => !material || p.accepted_materials.split(',').includes(material))
    .map((p) => ({
      point_id: p.id,
      name: p.name,
      distance_m: has ? Math.round(haversine(lat, lng, p.lat, p.lng)) : null,
      remaining_kg: p.capacity_per_day_kg - p.current_stock_kg,
      lat: p.lat,
      lng: p.lng,
    }))
    .sort((a, b) => (a.distance_m ?? 0) - (b.distance_m ?? 0))
  return {
    code: 200,
    body: {
      code: 0,
      message: 'ok',
      data: {
        order_id: 1,
        verification_code: 'DEMO01',
        status: 'PENDING',
        dispatch: {
          assigned_point_id: has && candidates.length ? candidates[0].point_id : 0,
          candidates: candidates.slice(0, 3),
          saved_carbon_kg: 0.42,
        },
        estimate_points: Math.round((Number(body.est_weight_kg) || 0) * 12),
      },
    },
  }
}

// ---------------------------------------------------------------------------
// 数字产品护照（DPP）：扫码 → 护照内容 + 三层完整性校验
//
// 与后端 batch_passport_handler.go 的两条端点对齐：
//   GET /api/v1/open/cert/chain/dpp/:batch_no          护照内容
//   GET /api/v1/open/cert/chain/dpp/:batch_no/verify   联合验证
// 判定全部**现算**，没有一个字面量 true。
// ---------------------------------------------------------------------------

/** 对外视图：字段与后端 BatchPassportView 同名同义，去掉内部字段 */
function passportView(p) {
  const { payload_hash, ...rest } = p
  return {
    batch_no: rest.batch_no,
    product_name: rest.product_name,
    product_name_display: rest.product_name_display,
    product_id: rest.product_id,
    registry_id: rest.registry_id,
    material_type: rest.material_type,
    material_type_display: rest.material_type_display,
    input_kg: rest.input_kg,
    output_kg: rest.output_kg,
    recycled_content_pct: rest.recycled_content_pct,
    carbon_footprint_kg: rest.carbon_footprint_kg,
    certified: rest.certified,
    cert_no: rest.cert_no,
    cert_type: rest.cert_type,
    seal_hash: rest.seal_hash,
    algo: rest.algo,
    status: rest.status,
    status_display: rest.status_display,
    created_at: rest.created_at,
    updated_at: rest.updated_at,
    ...optionalCompliance(rest),
  }
}

/** GB/T 24067-2024 字段：非空才带出去，与后端 omitempty 同语义 */
function optionalCompliance(p) {
  const keys = [
    'boundary',
    'standard_version',
    'pcr_reference',
    'uncertainty_note',
    'cutoff_note',
    'allocation_method',
    'primary_data_pct',
    'temporal_scope',
    'geo_scope',
    'biogenic_carbon_kg',
  ]
  const out = {}
  for (const k of keys) {
    if (p[k] !== undefined && p[k] !== null && p[k] !== '' && p[k] !== 0) out[k] = p[k]
  }
  return out
}

function findPassport(batchNo) {
  return SEALED.find((p) => p.batch_no === batchNo) || null
}

/**
 * 对外签名的时间点。
 *
 * 固定值而不是 Date.now()：签名绑定「某时刻这份内容」，演示要可复现 ——
 * 每次请求都换时间点会让「同一份护照两次签名不同」，看起来像签名不稳定。
 * 真实实现里这是签发时刻，属于不可变载荷的一部分。
 */
const DEMO_SIGNED_AT = '2026-12-27T00:00:00Z'

/**
 * 演示用两把密钥：当前 kid 在前，旧 kid 在后。
 *
 * 为什么要留旧密钥：ADR-032 写着「旧 kid 的公钥必须永久保留，否则历史凭证会被判成
 * 无法验证，用户在体感上跟被篡改是一回事」。这条承诺此前只有句子、没有证据。
 * 体验站因此留了一份旧密钥签名的凭证（见 LEGACY_SIGNED），JWKS 同时列两个 kid ——
 * 换密钥之后，旧凭证照样能验通，这才是可复制的承诺。
 */
const DEMO_KEYS = [
  loadDemoKey(),
  loadDemoKey(join(HERE, 'dpp-demo-key-2025.json')),
]

/** 用旧密钥签发过的批次：签发时间点也必须用当时的，不能用今天 */
const LEGACY_SIGNED = new Map([['SL2025HDPE005', { kid: 'demo-2025-06', signedAt: '2025-08-01T00:00:00Z' }]])

/** 参与对外签名的字段：唯一定义在 dpp-sign.signableFields（签名/验签两侧共用一份） */
function passportSignableFields(view) {
  return signableFields(view)
}

/** 护照对外签名（Ed25519 over JCS）。没有签发快照时如实返回空数组，不伪造签名 */
function passportSignatures(p) {
  // 历史记录：当时没有这层签名，现在也不能拿**当前**字段补签一份。
  // 补签的后果不是「多送一个便利」，而是给一份旧数据盖了一个它从来不曾有过的章，
  // 时间点还是今天 —— 那就是伪造。
  if (LEGACY_BATCHES.has(p.batch_no)) return []
  const snap = SIGN_SNAPSHOT.get(p.batch_no)
  // 快照缺失同样不补签：宁可说「无法验证」，也不能现场造一个签名出来。
  if (!snap) return []
  // 旧密钥签过的那批：用当时那把私钥与当时的时间点签，模拟「密钥轮换后的历史凭证」
  const old = LEGACY_SIGNED.get(p.batch_no)
  if (old) {
    const key = DEMO_KEYS.find((k) => k.kid === old.kid)
    if (!key) return [] // 旧私钥都不在了就别硬签：宁可无签名
    return [signPassport(JSON.parse(snap), old.signedAt, key)]
  }
  return [signPassport(JSON.parse(snap), DEMO_SIGNED_AT, DEMO_KEYS[0])]
}

function handleDPP(batchNo) {
  const p = findPassport(batchNo)
  if (!p) return { code: 404, body: { code: 404, message: 'passport not found', data: null } }
  return {
    code: 200,
    body: { code: 0, message: 'ok', data: { dpp: passportView(p), signatures: passportSignatures(p) } },
  }
}

function handleDPPVerify(batchNo) {
  const p = findPassport(batchNo)
  if (!p) return { code: 404, body: { code: 404, message: 'passport not found', data: null } }
  // 用**当前**记录重算信封哈希，再与签发时写下的印章比对：
  // 字段被改过 → 哈希变了 → 印章对不上 → seal_valid=false。这就是完整性校验。
  const payloadHash = sha256Hex(buildEnvelope(p))
  const sealValid = sealPassport(payloadHash) === p.seal_hash
  // 签名层：与后端同一套五态口径。这里验的是**冻结快照签出的那份签名**对**当前记录**——
  // 有人改了内容而签名还停在旧快照时，必然 invalid。这正是「落库签名」的价值。
  const sigs = passportSignatures(p)
  let signatureState = 'absent'
  let signatureKid = ''
  let signatureSignedAt = ''
  if (sigs.length > 0) {
    signatureKid = sigs[0].kid
    signatureSignedAt = sigs[0].signed_at
    const r = verifyOffline(passportSignableFields(passportView(p)), sigs[0], buildJwks(DEMO_KEYS))
    signatureState = r.valid ? 'valid' : 'invalid'
  }
  // 签名验不过 ⇒ 内容与承诺对不上，整体必须判无效；absent 是历史遗留，不据此判伪造。
  const valid = sealValid && signatureState !== 'invalid'
  return {
    code: 200,
    body: {
      code: 0,
      message: 'ok',
      data: {
        dpp: passportView(p),
        // 双签：HMAC 管库内完整性，Ed25519 管「第三方可离线验」。
        // 历史记录只有 HMAC 时这里就是空数组，绝不补造签名。
        signatures: sigs,
        seal_valid: sealValid,
        seal_algo: p.algo,
        // eIDAS 需要真实 RSA 证书与私钥，演示环境不做：诚实地报「未应用」，
        // 而不是拿一个未校验过的印章冒充通过。
        eidas_valid: false,
        eidas_status: 'absent',
        content_valid: sealValid,
        // 签名层状态：valid / invalid / absent（与后端同名同义）
        signature_state: signatureState,
        signature_kid: signatureKid,
        signature_signed_at: signatureSignedAt,
        // 未跑 UNTP/ESPR 规则检查就报 pass 等于假绿，这里按后端语义报 skip。
        conformance_status: 'skip',
        conformance_errors: [],
        valid,
      },
    },
  }
}

/**
 * GS1 Digital Link 解析：支持完整 URI 与紧凑 QR 段。
 * 只做「从链接里捞批号」这一件事，捞不到就 404 —— 猜一个批号比报错更坏。
 */
function handleResolve(raw) {
  const uri = decodeURIComponent(raw)
  let batchNo = ''
  const q = uri.match(/[?&](?:batch|batch_no|21)=([^&]+)/i)
  if (q) batchNo = q[1]
  if (!batchNo) {
    // 形如 /01/<gtin>/10/<batch> 或 /01/<gtin>/254/<batch>。
    // 第 5 位是 GS1 应用标识（AI），后端 batch_passport_handler 用的是 254，
    // 只认 10 会让「后端签发的二维码扫回来」这条路在体验站里失效。
    const seg = uri.match(/\/01\/(\d{8,14})(?:\/(?:\d{2,4}\/)?([^/?#]+))?/)
    if (seg) batchNo = seg[2] || ''
  }
  if (!batchNo) {
    const compact = uri.match(/(SL\d{4}[A-Z]{3,6}\d{2,4})/i)
    if (compact) batchNo = compact[1]
  }
  const p = batchNo ? findPassport(batchNo) : null
  if (!p) return { code: 404, body: { code: 404, message: 'passport not found', data: null } }
  return {
    code: 200,
    body: {
      code: 0,
      message: 'ok',
      data: {
        dpp: passportView(p),
        uri,
        domain: 'dpp.plastic-chain.demo',
        gtin: p.product_id || '',
        batch_no: p.batch_no,
        serial_no: '',
        gs1_digital_uri: `https://dpp.plastic-chain.demo/01/${p.product_id || ''}/10/${p.batch_no}`,
      },
    },
  }
}

/**
 * 溯源：`GET /source/:code`。
 *
 * 这个页面本来就是入口态（空白查询框），不像证书那样伪造了一张证书；
 * 但它同样只能查到自己没有的数据 → 永远「查询失败」。给完整链路：
 * 溯源码 → 产品 + 生产者认证 → 认证里的 verify_url 指回该批次护照，
 * 于是「扫码看到的东西」和「护照上被签发的东西」能被同一条线索连起来。
 *
 * 关键点：producer.payload_hash 不写在 fixture 里，而是按 trace 的 batch_no
 * 从现算的护照信封哈希里取。哈希只有一个来源，篡改开关一开，
 * 溯源页与护照页会同时变红，不会出现「一边绿一边红」的自欺欺人。
 */
function handleTrace(code) {
  const key = String(code).trim().toUpperCase()
  const trace = TRACES.find((t) => t.code === key)
  if (!trace) {
    return { code: 404, body: { code: 404, message: 'source not found', data: null } }
  }
  const sealed = SEALED.find((p) => p.batch_no === trace.batch_no)
  const payloadHash = sealed ? sealed.payload_hash : ''
  return {
    code: 200,
    body: {
      code: 0,
      message: 'ok',
      data: {
        ...trace,
        producer: { ...trace.producer, payload_hash: payloadHash },
      },
    },
  }
}

/**
 * 碳减排证书：`/certificates/:cert_no` 与 `/certificates/me`。
 *
 * 之前这两条落到 `/api/` 兜底 → 200 空信封，于是「我的证书」显示三行 0，
 * 单张证书页画出一张 0.00 kg 的**看起来很像真的**证书。空信封比报错更坏：
 * 报错会被看见，空数据会被人当成真实结果。
 * 现在给真 fixture，查不到就 404（页面会显示加载失败，而不是伪造一张证书）。
 */
function handleCert(certNo) {
  const cert = CERTS.find((c) => c.cert_no === certNo) || null
  if (!cert) return { code: 404, body: { code: 404, message: 'certificate not found', data: null } }
  return { code: 200, body: { code: 0, message: 'ok', data: cert } }
}

async function serveStatic(req, url, res) {
  const rel = decodeURIComponent(url.pathname)
  let filePath = join(DIST, rel)
  try {
    const s = await stat(filePath)
    if (s.isDirectory()) filePath = join(filePath, 'index.html')
  } catch {
    filePath = join(DIST, 'index.html') // 前端路由（createWebHistory）刷新回落
  }
  try {
    const raw = await readFile(filePath)
    // 只压文本类产物：图片/字体本来就不该再压一遍（压了反而更大、还白费 CPU）
    const ext = extname(filePath)
    const compressible = COMPRESSIBLE.has(ext) && raw.length > 1024
    const acceptsGzip = String(req.headers['accept-encoding'] || '').includes('gzip')
    const buf = compressible && acceptsGzip && !NO_GZIP ? gzipSync(raw) : raw
    const headers = { 'Content-Type': MIME[ext] || 'application/octet-stream', Vary: 'Accept-Encoding' }
    if (buf !== raw) headers['Content-Encoding'] = 'gzip'
    res.writeHead(200, headers)
    await pacedWrite(res, buf)
  } catch {
    res.writeHead(404)
    res.end('not found')
  }
}

/**
 * 按 --latency / --bandwidth 慢速写响应体。
 * 两个参数都为 0 时退化成一次 res.end(buf)，与没有节流时完全一致（零开销）。
 */
async function pacedWrite(res, buf) {
  if (!LATENCY_MS && !BANDWIDTH_KBPS) {
    res.end(buf)
    return
  }
  if (LATENCY_MS) await sleep(LATENCY_MS)
  const chunk = BANDWIDTH_KBPS ? Math.max(512, Math.round(BANDWIDTH_KBPS * 1024 * 0.05)) : buf.length
  const perChunkMs = BANDWIDTH_KBPS ? (chunk / (BANDWIDTH_KBPS * 1024)) * 1000 : 0
  for (let off = 0; off < buf.length; off += chunk) {
    res.write(buf.subarray(off, Math.min(off + chunk, buf.length)))
    if (perChunkMs) await sleep(Math.round(perChunkMs))
  }
  res.end()
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms))
}

/**
 * 只在 `/api/<版本>/<子路径>` 这一层命中。
 *
 * 为什么不用 endsWith：体验站同一个端口既发 API 又发前端页面，路径空间是重叠的。
 * `endsWith('/planets')` 曾经把前台路由 `GET /planets` 也吃掉，直接访问那一页
 * 拿到一段 JSON —— 页面看起来「白屏」，控制台却一个错都没有。
 * 判定规则只允许末尾多一个斜杠，其余一律不认。
 */
function isApiEndpoint(pathname, sub) {
  const trimmed = pathname.replace(/\/+$/, '')
  const m = trimmed.match(/^.*\/api\/[^/]+\/(.+)$/)
  return !!m && `/${m[1]}` === sub
}

function makeServer() {
  const server = createServer(async (req, res) => {
    const url = new URL(req.url, `http://localhost:${PORT}`)
    if (DEBUG_LOG) {
      // 在响应结束时才记状态码：分支里已经写过头，这里只读取
      res.on('finish', () => accessLog(req.method, url.pathname, res.statusCode))
    }
    if (req.method === 'OPTIONS') {
      res.writeHead(204, CORS)
      res.end()
      return
    }
    if (isApiEndpoint(url.pathname, '/recovery-points/near')) {
      const { code, body } = handleNear(url)
      await json(res, code, body)
      return
    }
    // 回收点列表（不带坐标的「有哪些点位」）：商城选自提点、投放点下拉都靠它。
    // 早前这类请求落到 /api/ 兜底回 data:{}，页面上就是「一个点位都没有」。
    if (isApiEndpoint(url.pathname, '/recovery-points')) {
      await json(res, 200, { code: 0, message: 'ok', data: { items: FIXTURE.points, total: FIXTURE.points.length } })
      return
    }
    // 星球解锁（星球页）：解锁状态现算，避免写死。
    // 必须落在 API 段内：早前用 endsWith('/planets') 把前台路由 GET /planets 也吃掉，
    // 直接访问该页会得到一段 JSON，而不是渲染好的页面。
    if (isApiEndpoint(url.pathname, '/planets')) {
      await json(res, 200, { code: 0, message: 'ok', data: handlePlanets() })
      return
    }
    // 积分商城列表：口径与后端 ListActive 一致 —— 售罄不进列表，stock_status 由库存派生。
    if (isApiEndpoint(url.pathname, '/exchange-items')) {
      const list = MALL_ITEMS.filter((it) => it.is_active && it.stock_quantity > 0).map((it) => ({
        ...it,
        stock_status: deriveStockStatus(it.stock_quantity),
      }))
      await json(res, 200, { code: 0, message: 'ok', data: { items: list, total: list.length } })
      return
    }
    // 溯源：`/source/:code`（Trace 页）
    const traceOne = url.pathname.match(/\/source\/([^/]+)$/)
    if (traceOne && !/\/share-poster$/.test(url.pathname)) {
      const { code, body } = handleTrace(decodeURIComponent(traceOne[1]))
      await json(res, code, body)
      return
    }
    // 证书：`me` 必须在 `:cert_no` 之前，否则 "me" 会被当成一张证书号。
    // 统一走 isApiEndpoint：endsWith 只在「当前没有同名前台路由」时才是安全的，
    // 这种安全性靠人记，不靠代码守 —— 哪天页面多一条 /certificates/me 就静默坏。
    if (isApiEndpoint(url.pathname, '/certificates/me')) {
      await json(res, 200, { code: 0, message: 'ok', data: { certificates: CERTS } })
      return
    }
    // 签发：演示里点「签发证书」不该弹错，直接回第一条（假签发，不落库）
    if (isApiEndpoint(url.pathname, '/certificates/issue') && req.method === 'POST') {
      await json(res, 201, { code: 0, message: 'ok', data: CERTS[0] })
      return
    }
    const certOne = url.pathname.match(/\/certificates\/([^/]+)$/)
    if (certOne) {
      const { code, body } = handleCert(decodeURIComponent(certOne[1]))
      await json(res, code, body)
      return
    }
    // 公钥集（JWKS）：对外可验证的另一半。公钥可长期缓存、可随凭证一起带走，
    // 私钥永不出现在任何响应里。旧 kid 的公钥必须永久保留 —— 否则历史凭证
    // 会被判成「无法验证」，用户在体感上跟「被篡改」是一回事。
    if (url.pathname === `/api/v1${JWKS_PATH}` || url.pathname === JWKS_PATH) {
      // 列**全部**历史 kid：删掉旧公钥等于让旧凭证变成「无法验证」
      await json(res, 200, buildJwks(DEMO_KEYS))
      return
    }
    const dppVerify = url.pathname.match(/\/open\/cert\/chain\/dpp\/([^/]+)\/verify$/)
    if (dppVerify) {
      const { code, body } = handleDPPVerify(decodeURIComponent(dppVerify[1]))
      await json(res, code, body)
      return
    }
    const dppResolve = url.pathname.match(/\/open\/cert\/chain\/dpp\/resolve\/(.+)$/)
    if (dppResolve) {
      const { code, body } = handleResolve(dppResolve[1])
      await json(res, code, body)
      return
    }
    // 二维码端点：真后端用 go-qrcode 出 PNG，体验站没有编码器。
    // 必须**显式 404**，否则落到 /api/ 兜底回一个 200 JSON，
    // 前端把 JSON 当图片塞进 <img> —— 页面变成一张破图且不报错（静默坏）。
    if (/\/open\/cert\/chain\/dpp\/[^/]+\/qr$/.test(url.pathname)) {
      await json(res, 404, { code: 404, message: 'qr issued by signing service; demo server has no encoder', data: null })
      return
    }
    const dppOne = url.pathname.match(/\/open\/cert\/chain\/dpp\/([^/]+)$/)
    if (dppOne && dppOne[1] !== 'search') {
      const { code, body } = handleDPP(decodeURIComponent(dppOne[1]))
      await json(res, code, body)
      return
    }
    if (isApiEndpoint(url.pathname, '/auth/refresh')) {
      await json(res, 200, {
        code: 0,
        message: 'ok',
        data: { access_token: 'demo-token', refresh_token: 'demo-refresh' },
      })
      return
    }
    if (isApiEndpoint(url.pathname, '/recycling-orders/submit')) {
      const { code, body } = handleSubmit(await readBody(req))
      await json(res, code, body)
      return
    }
    if (url.pathname.startsWith('/api/')) {
      await json(res, 200, { code: 0, message: 'ok', data: {} })
      return
    }
    await serveStatic(req, url, res)
  })
  // 大屏页（/dashboard）要一条 WS 流。体验站原本没有 WS：浏览器连后端 8080 会被自家 CSP
  // （connect-src 'self' wss: https:）拦住，页面上永远是「出错了，请点击重试」。
  // 这里在同一个端口上就地提供 /ws/dashboard，于是前端只要连同源即可，CSP、离线演示都不再打架。
  server.on('upgrade', (req, socket, head) => handleUpgrade(req, socket, head))
  return server
}

/* ------------------------------------------------------------------ *
 * 极简 WebSocket：只做体验站大屏需要的那一点点（文本帧推送 + 心跳/关闭应答）
 * 不引入 ws 依赖，是为了让体验站保持「node 单文件、零安装」的演示前提。
 * ------------------------------------------------------------------ */
const WS_GUID = '258EAFA5-E914-47DA-95CA-C5AB0DC85B11'

function wsFrameText(text) {
  const payload = Buffer.from(String(text), 'utf8')
  const len = payload.length
  let head
  if (len < 126) {
    head = Buffer.from([0x81, len])
  } else if (len < 65536) {
    head = Buffer.alloc(4)
    head[0] = 0x81
    head[1] = 126
    head.writeUInt16BE(len, 2)
  } else {
    head = Buffer.alloc(10)
    head[0] = 0x81
    head[1] = 127
    head.writeBigUInt64BE(BigInt(len), 2)
  }
  return Buffer.concat([head, payload])
}

/**
 * 体验站大屏的演示快照：字段口径与后端 /ws/dashboard 一致（ws.js 的 shapeSnapshot 只认这些），
 * 数值来自 fixtures 的库存，外加一条缓慢爬升的「今日回收」让折线看得出走势。
 * 这是**体验站演示数**，不是真实库数据 —— 页面上也不该被当成经营事实。
 */
function buildDemoSnapshot(tick) {
  const active = (FIXTURE.points || []).filter((p) => p.status === 'ACTIVE')
  const stocks = active.map((p) => Number(p.current_stock_kg) || 0)
  const baseRecycled = 24.3 // 与 backend/cmd/seeddemo 播的演示库对齐，方便两边对照
  const recycled = baseRecycled + tick * 0.6
  return {
    type: 'snapshot',
    ts: Date.now(),
    total_recycled_kg: Number(recycled.toFixed(2)),
    total_carbon_kg: Number((recycled * 0.65).toFixed(2)),
    active_points: active.length,
    today_orders: 6 + (tick % 5),
    total_users: 2,
    points_circulated: Math.round(recycled * 12),
    recovery_points: active
      .map((p) => ({ id: p.id, name: p.name, stock_kg: Number(p.current_stock_kg) || 0 }))
      .sort((a, b) => b.stock_kg - a.stock_kg)
      .slice(0, 5),
    _demo: stocks.length ? 'experience-station' : 'experience-station-empty',
  }
}

function handleUpgrade(req, socket, head) {
  const url = new URL(req.url, `http://localhost:${PORT}`)
  if (url.pathname.replace(/\/+$/, '') !== '/ws/dashboard') {
    socket.end('HTTP/1.1 404 Not Found\r\n\r\n')
    return
  }
  const key = req.headers['sec-websocket-key']
  if (!key) {
    socket.end('HTTP/1.1 400 Bad Request\r\n\r\n')
    return
  }
  const accept = createHash('sha1').update(key + WS_GUID).digest('base64')
  socket.write(
    'HTTP/1.1 101 Switching Protocols\r\n' +
      'Upgrade: websocket\r\n' +
      'Connection: Upgrade\r\n' +
      `Sec-WebSocket-Accept: ${accept}\r\n\r\n`
  )

  let tick = 0
  const push = () => {
    if (socket.destroyed || !socket.writable) return
    try {
      socket.write(wsFrameText(JSON.stringify(buildDemoSnapshot(tick++))))
    } catch (e) {
      /* 对端已走，交给下面的 close 事件收尾 */
    }
  }
  push() // 首帧立刻发：骨架屏不用等一个心跳周期
  const timer = setInterval(push, 2000)

  const stop = () => {
    clearInterval(timer)
    try {
      socket.destroy()
    } catch (e) {
      /* ignore */
    }
  }
  socket.on('close', stop)
  socket.on('error', stop)
  // 客户端可能发 close/ping：只用最小代价回一句，不解析掩码负载（体验站不需要读客户端数据）
  socket.on('data', (buf) => {
    if (!buf || !buf.length) return
    const opcode = buf[0] & 0x0f
    if (opcode === 0x8) {
      // 关闭握手：回一个 close 帧再断
      try {
        socket.write(Buffer.from([0x88, 0x00]))
      } catch (e) {
        /* ignore */
      }
      stop()
      return
    }
    if (opcode === 0x9) {
      try {
        socket.write(Buffer.from([0x8a, 0x00])) // pong（空负载够用）
      } catch (e) {
        /* ignore */
      }
    }
  })
  if (head && head.length) socket.unshift(head)
}

async function selftest() {
  const server = makeServer()
  await new Promise((r) => server.listen(0, '127.0.0.1', r))
  const base = `http://127.0.0.1:${server.address().port}`
  const checks = []
  try {
    const near = await (await fetch(`${base}/api/v1/recovery-points/near?lat=36.054778&lng=103.777496`)).json()
    checks.push(['near 返回 3 个点', near.data.points.length === 3])
    checks.push(['near 距离升序且首个为 0m', near.data.points[0].distance_m === 0])
    const submit = await (
      await fetch(`${base}/api/v1/recycling-orders/submit`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ material_type: 'PET', est_weight_kg: 2, origin_lat: 36.054778, origin_lng: 103.777496 }),
      })
    ).json()
    checks.push(['submit 派到最近的可收 PET 的点', submit.data.dispatch.assigned_point_id === 1])
    checks.push(['submit 预估积分按 12/kg', submit.data.estimate_points === 24])
    const empty = await (await fetch(`${base}/api/v1/whatever`)).json()
    checks.push(['未知接口回空信封', empty.code === 0])

    // 护照链路：这三条守的是「验证是真的」
    const dpp = await (await fetch(`${base}/api/v1/open/cert/chain/dpp/SL2026PET001`)).json()
    checks.push(['护照内容可取', dpp.data && dpp.data.dpp && dpp.data.dpp.seal_hash.length === 64])
    const ver = await (await fetch(`${base}/api/v1/open/cert/chain/dpp/SL2026PET001/verify`)).json()
    checks.push(['完好护照验证通过', ver.data.seal_valid === true && ver.data.content_valid === true])
    checks.push(['eIDAS 诚实报未应用', ver.data.eidas_status === 'absent' && ver.data.eidas_valid === false])
    // 签名层必须出现在联合验证里：只看 seal 就报 valid，等于替「没验过的签名」背书。
    checks.push(['联合验证报签名层且为 valid', ver.data.signature_state === 'valid' && ver.data.valid === true])
    // 篡改控制：同一进程内改字段、不重算印章，验证必须转红（验证不是摆设）
    const victim = SEALED.find((p) => p.batch_no === 'SL2026PET001')
    const savedCarbon = victim.carbon_footprint_kg
    victim.carbon_footprint_kg = savedCarbon * 3
    const tampered = await (await fetch(`${base}/api/v1/open/cert/chain/dpp/SL2026PET001/verify`)).json()
    victim.carbon_footprint_kg = savedCarbon
    checks.push(['篡改后验证失败', tampered.data.seal_valid === false && tampered.data.valid === false])
    // 签名是冻结快照签出的：内容被改而签名未变，签名层必须转红（这是「落库签名」的意义）
    checks.push(['篡改后签名层报 invalid', tampered.data.signature_state === 'invalid'])
    const resolved = await (
      await fetch(`${base}/api/v1/open/cert/chain/dpp/resolve/${encodeURIComponent('https://x/01/0690123456789012/10/SL2026PET001')}`)
    ).json()
    checks.push(['GS1 链接解析出批号', resolved.data.batch_no === 'SL2026PET001'])
    // 后端签发的 QR 链接用的是 AI=254，扫回来也要能解析
    const resolved254 = await (
      await fetch(`${base}/api/v1/open/cert/chain/dpp/resolve/${encodeURIComponent('https://id.example.eu/01/0690123456789012/254/SL2026PET001')}`)
    ).json()
    checks.push(['254 段链接解析出批号', resolved254.data.batch_no === 'SL2026PET001'])
    const qrRes = await fetch(`${base}/api/v1/open/cert/chain/dpp/SL2026PET001/qr`)
    checks.push(['QR 端点显式 404 不冒充图片', qrRes.status === 404])

    // 对外签名（ADR-032）：验证者拿公钥就能离线核，不必先相信平台。
    // 这里守四个契约：正常通过、改一个字节失败、改时间点失败、换 kid 变「无法验证」。
    const jwks = await (await fetch(`${base}/api/v1${JWKS_PATH}`)).json()
    checks.push([
      '公钥集可用（JWK OKP / Ed25519，带 kid 与有效期）',
      Array.isArray(jwks.keys) && jwks.keys.length > 0 && jwks.keys[0].kty === 'OKP' && !!jwks.keys[0].kid,
    ])
    const passBody = dpp.data
    const publicOf = (view) => signableFields(view)
    const sigs = passBody.signatures
    checks.push(['护照携带对外签名', Array.isArray(sigs) && sigs.length === 1 && sigs[0].algo === SIG_ALGO])
    const good = verifyOffline(publicOf(passBody.dpp), sigs[0], jwks)
    checks.push(['正常态：离线验签有效', good.valid === true])
    // 改一个字节：碳足迹 192.40 → 192.41
    const tamperedView = { ...passBody.dpp, carbon_footprint_kg: 192.41 }
    checks.push([
      '改一个字节：离线验签必须失败（不是「有效」）',
      verifyOffline(publicOf(tamperedView), sigs[0], jwks).valid === false,
    ])
    // 改时间点：签名必须绑定 signed_at，否则等于签了一张空白支票
    const shifted = { ...sigs[0], signed_at: '2026-12-28T00:00:00Z' }
    checks.push([
      '改 signed_at：离线验签必须失败',
      verifyOffline(publicOf(passBody.dpp), shifted, jwks).valid === false,
    ])
    // 换 kid：公钥集里没有 → 必须是「无法验证」而不是「有效」也不是「伪造成功」
    const otherKid = { ...sigs[0], kid: 'nope-2030' }
    const kidRes = verifyOffline(publicOf(passBody.dpp), otherKid, jwks)
    checks.push([
      '换 kid：判「无法验证」而非「有效」',
      kidRes.valid === false && kidRes.reason === 'unknown_kid',
    ])
    // JWKS 里绝不能出现私钥材料（这条比算法对错更要命）
    checks.push([
      '公钥集不泄露私钥字段',
      !JSON.stringify(jwks).match(/private|d:|p:|q:|dp:|dq:|qi:/i),
    ])

    // 历史护照（签发于双签上线前）：必须**没有**对外签名，但 HMAC 印章仍然有效。
    // 这一条守的是「不补签」：拿当前字段现场签一个，等于给旧数据盖它从未有过的章。
    const legacy = await (await fetch(`${base}/api/v1/open/cert/chain/dpp/SL2025PPW004/verify`)).json()
    const legacySigs = legacy.data && legacy.data.signatures
    checks.push(['历史护照不携带对外签名（不补签）', Array.isArray(legacySigs) && legacySigs.length === 0])
    checks.push(['历史护照的 HMAC 印章仍然有效（库内完整）', legacy.data && legacy.data.seal_valid === true])

    // 静态资源必须支持 gzip：线上托管默认就压，体验站不压的话「弱网首屏」测出来的
    // 是一份不存在的部署形态 —— 原始 502KB 按 1.6Mbps 传要 2.5s，全算到首屏账上。
    // 没有 dist 时静态分支只能 404，这两条在本机/CI 都没意义，标 skip 而不是 fail。
    if (existsSync(join(DIST, 'index.html'))) {
      const gz = await fetch(`${base}/`, { headers: { 'Accept-Encoding': 'gzip' } })
      checks.push(['首页响应带 Content-Encoding: gzip', gz.headers.get('content-encoding') === 'gzip'])
      const plain = await fetch(`${base}/`, { headers: { 'Accept-Encoding': 'identity' } })
      checks.push(['不接受 gzip 时回原始字节（Vary 守住了缓存正确性）', plain.headers.get('content-encoding') === null && plain.headers.get('vary') === 'Accept-Encoding'])
    } else {
      checks.push(['首页响应带 Content-Encoding: gzip', 'skip'])
      checks.push(['不接受 gzip 时回原始字节（Vary 守住了缓存正确性）', 'skip'])
    }
    // 密钥轮换：JWKS 必须同时列出当前与旧 kid，旧凭证用旧公钥仍能验通。
    // 删掉旧公钥的后果不是「少一条记录」，而是把一批真凭证判成「无法验证」——
    // 在用户那儿跟「被篡改」是一回事。
    const kids = (jwks.keys || []).map((k) => k.kid)
    checks.push(['公钥集同时保留当前与历史 kid', kids.length >= 2 && kids.every((k) => typeof k === 'string' && k)])
    const rotated = await (await fetch(`${base}/api/v1/open/cert/chain/dpp/SL2025HDPE005/verify`)).json()
    const rSigs = (rotated.data && rotated.data.signatures) || []
    checks.push(['旧密钥签发的凭证仍携带签名', rSigs.length === 1 && rSigs[0].kid === 'demo-2025-06'])
    checks.push([
      '旧 kid 的凭证用历史公钥仍能验通（轮换不废凭证）',
      rSigs.length === 1 && verifyOffline(signableFields(rotated.data.dpp), rSigs[0], jwks).valid === true,
    ])

    // 证书：空信封会让页面画出一张 0.00 kg 的证书，必须给真数、查不到就 404
    const mine = await (await fetch(`${base}/api/v1/certificates/me`)).json()
    checks.push(['我的证书非空', Array.isArray(mine.data.certificates) && mine.data.certificates.length === 2])
    const one = await (await fetch(`${base}/api/v1/certificates/CERT-CN-2026-0007`)).json()
    checks.push(['单证书取到真减碳量', one.data.carbon_kg === 192.4 && one.data.source_ref === 'SL2026PET001'])
    const missing = await fetch(`${base}/api/v1/certificates/CERT-NOPE`)
    checks.push(['未知证书 404 而非造一张假证书', missing.status === 404])

    // 护照 → 证书这条跳转必须有落点：护照上的 cert_no 点过去 404，
    // 演示时就变成「点一下没反应」，而且没有任何报错提示。
    const passCertNo = (dpp.data && dpp.data.dpp && dpp.data.dpp.cert_no) || ''
    const passCertRes = await fetch(`${base}/api/v1/certificates/${encodeURIComponent(passCertNo)}`)
    checks.push(['护照上的认证编号点得进证书', !!passCertNo && passCertRes.status === 200])
    if (passCertRes.status === 200) {
      const passCertBody = await passCertRes.json()
      checks.push(['证书回指同一批次（两条线双向可跳）', passCertBody.data.source_ref === 'SL2026PET001'])
      // 护照对外视图按后端语义不暴露 payload_hash（只给 seal_hash + algo），
      // 所以这里与服务端现算的信封信封比，而不是跟视图字段比。
      const petSealed = SEALED.find((p) => p.batch_no === 'SL2026PET001')
      checks.push([
        '证书的 payload_hash 与该批次现算信封同源（不是各自写一份）',
        !!petSealed && passCertBody.data.payload_hash === petSealed.payload_hash,
      ])
    }

    // 溯源：一个码走到底，且认证里的 verify_url 指回该批次护照（两条线得能互跳）
    const src = await (await fetch(`${base}/api/v1/source/SL-LZ-2026-001`)).json()
    checks.push([
      '溯源码给到产品 + 认证 + 时间线',
      src.data.product.badge_level === 'GOLD' && src.data.producer.certified === true && src.data.timeline.length === 3,
    ])
    checks.push(['认证链回同批次护照', src.data.producer.verify_url === '/dpp-scan?batch=SL2026PET001'])
    // 哈希必须来自现算的信封，而不是 fixture 里另写一份字符串：
    // 与护照页展示的 payload_hash 逐字相同，才叫「同一个来源」。
    const petPassport = SEALED.find((p) => p.batch_no === 'SL2026PET001')
    checks.push([
      '溯源页哈希 = 该批次护照现算信封哈希',
      !!petPassport && src.data.producer.payload_hash === petPassport.payload_hash,
    ])
    checks.push(['第一条溯源哈希命中回归锚点', src.data.producer.payload_hash === '0b22aa8228d02cda730ddc02b171d0dcbad609d9e805b380243346bc8e2ad9fe'])
    const src2 = await (await fetch(`${base}/api/v1/source/SL-LZ-2026-002`)).json()
    checks.push([
      '第二条溯源码走另一条料、另一批护照',
      src2.data.product.material_type === 'HDPE' && src2.data.producer.verify_url === '/dpp-scan?batch=SL2026HDPE002',
    ])
    const hdpePassport = SEALED.find((p) => p.batch_no === 'SL2026HDPE002')
    checks.push([
      '两条溯源各自钉在自己的批次哈希上',
      !!hdpePassport &&
        src2.data.producer.payload_hash === hdpePassport.payload_hash &&
        src2.data.producer.payload_hash !== src.data.producer.payload_hash,
    ])
    const noSrc = await fetch(`${base}/api/v1/source/NOPE`)
    checks.push(['未知溯源码 404', noSrc.status === 404])

    // 商城：空信封会让页面永远显示「暂无商品」，看起来像没做
    const mall = await (await fetch(`${base}/api/v1/exchange-items`)).json()
    const mallItems = (mall.data && mall.data.items) || []
    checks.push(['商城有可兑换商品', mallItems.length === 3])
    checks.push(['售罄商品不进 C 端列表', !mallItems.some((it) => it.stock_quantity <= 0)])
    checks.push([
      '库存状态按同一口径派生',
      mallItems.every((it) => it.stock_status === deriveStockStatus(it.stock_quantity)) &&
        mallItems.some((it) => it.stock_status === 'low') &&
        mallItems.some((it) => it.stock_status === 'sufficient'),
    ])
    const pts = await (await fetch(`${base}/api/v1/recovery-points`)).json()
    checks.push(['回收点列表非空（商城自提点靠它）', Array.isArray(pts.data.items) && pts.data.items.length === 3])

    // 星球：解锁状态必须是算出来的，不是写死的
    const pl = await (await fetch(`${base}/api/v1/planets`)).json()
    const plData = pl.data || {}
    const unlockedCodes = (plData.planets || []).filter((p) => p.is_unlocked).map((p) => p.code)
    checks.push(['星球数据有返回且解锁是按门槛算的', unlockedCodes.length === 2 && unlockedCodes.indexOf('SPROUT') >= 0])
    checks.push(['下一个星球门槛与当前星球口径一致', plData.next_planet_kg === 20 && plData.current_planet === 'SPROUT'])
    // 端点与前台路由同名时，endsWith 匹配会把页面请求当 API 吃掉（返回一段 JSON）。
    // 直接访问 /planets 必须拿到 HTML 外壳，否则深链演示就废了。
    // 没有 dist 时这条断言在本机/CI 上都没意义（静态分支只能 404），
    // 标成 skip 而不是 fail —— 否则要么假红，要么为了它硬加一次构建。
    if (existsSync(join(DIST, 'index.html'))) {
      const pageRes = await fetch(`${base}/planets`)
      const pageBody = await pageRes.text()
      checks.push([
        '前台 /planets 仍返回页面而不是 JSON',
        pageRes.status === 200 && /<div id="app"/.test(pageBody) && !/^{\"code\"/.test(pageBody.trim()),
      ])
    } else {
      checks.push(['前台 /planets 仍返回页面而不是 JSON', 'skip'])
    }
    // 体验站产物必须是「同源」口径。正式部署口径（例如 api.plastic-chain.local）被打进
    // 体验站 dist 时，浏览器会把接口发到一个不存在的域名（net::ERR_ADDRESS_UNREACHABLE），
    // 整站只剩「点了没反应 / 数据全空」，而构建日志一切正常 —— 这条断言把它变成红灯。
    if (existsSync(join(DIST, 'index.html'))) {
      const hits = []
      try {
        const assetsDir = join(DIST, 'assets')
        for (const f of (await readdir(assetsDir)).filter((n) => n.endsWith('.js'))) {
          const src = await readFile(join(assetsDir, f), 'utf8')
          const m = src.match(/https?:\/\/[a-z0-9.-]*\.local\b/gi)
          if (m) hits.push(`${f} → ${m[0]}`)
        }
      } catch (e) {
        hits.push(`读不到 dist/assets：${e.message}`)
      }
      checks.push([
        hits.length ? `体验站产物不得把接口打到外部域名（命中 ${hits[0]}，用 npm run build:demo 重建）` : '体验站产物不把接口打到外部域名',
        hits.length === 0,
      ])
    } else {
      checks.push(['体验站产物不把接口打到外部域名', 'skip'])
    }
    // 体验站是对外服务的静态站点，.map 一旦跟着产物走，等于把源码（含内部注释与接口细节）
    // 和几 MB 体积一起发出去。构建里已经默认关掉，这条断言守住「别再被打开」。
    if (existsSync(join(DIST, 'index.html'))) {
      const maps = []
      const walk = async (dir) => {
        for (const ent of await readdir(dir, { withFileTypes: true })) {
          const p = join(dir, ent.name)
          if (ent.isDirectory()) await walk(p)
          else if (ent.name.endsWith('.map')) maps.push(p)
        }
      }
      try {
        await walk(DIST)
      } catch (e) {
        maps.push(`读不到 dist：${e.message}`)
      }
      checks.push([
        maps.length ? `体验站产物不得带 sourcemap（命中 ${maps[0]}，用 npm run build:demo 重建）` : '体验站产物不带 sourcemap',
        maps.length === 0,
      ])
    } else {
      checks.push(['体验站产物不带 sourcemap', 'skip'])
    }
    // 判定函数本身也要守：同名前台路由不能被当成 API。这是上面那条断言的通用形态，    // 换个端点复用时不用再各写一遍「有没有被吃掉」。
    checks.push([
      'isApiEndpoint 不把同名前台路由当 API',
      isApiEndpoint('/planets', '/planets') === false &&
        isApiEndpoint('/api/v1/planets', '/planets') === true &&
        isApiEndpoint('/api/v1/planets/', '/planets') === true &&
        isApiEndpoint('/api/v2/recovery-points', '/recovery-points') === true &&
        isApiEndpoint('/map-nearby/recovery-points', '/recovery-points') === false &&
        // 多段子路径（证书 / 刷新令牌 / 投递）也要按同一口径判：
        // 体验站四条端点本轮已从 endsWith 改成 isApiEndpoint，这就是它们的守卫
        isApiEndpoint('/api/v1/certificates/me', '/certificates/me') === true &&
        isApiEndpoint('/certificates/me', '/certificates/me') === false &&
        isApiEndpoint('/api/v1/certificates/issue', '/certificates/issue') === true &&
        isApiEndpoint('/api/v1/auth/refresh', '/auth/refresh') === true &&
        isApiEndpoint('/api/v1/recycling-orders/submit', '/recycling-orders/submit') === true &&
        isApiEndpoint('/recycling-orders/submit', '/recycling-orders/submit') === false,
    ])
    // 大屏 WS：体验站必须自己提供流。否则前端会去打后端 8080，被自家 CSP
    // （connect-src 'self' wss: https:）拦掉，页面只剩「出错了，请点击重试」。
    const wsSnap = typeof WebSocket === 'undefined'
      ? 'skip'
      : await new Promise((resolve) => {
          let done = false
          const sock = new WebSocket(`ws://127.0.0.1:${server.address().port}/ws/dashboard`)
          const timer = setTimeout(() => {
            if (!done) { done = true; try { sock.close() } catch (e) {} resolve(null) }
          }, 4000)
          sock.onmessage = (ev) => {
            if (done) return
            done = true
            clearTimeout(timer)
            try { sock.close() } catch (e) {}
            try { resolve(JSON.parse(ev.data)) } catch (e) { resolve(null) }
          }
          sock.onerror = () => { if (!done) { done = true; clearTimeout(timer); resolve(null) } }
        })
    if (wsSnap !== 'skip') {
      checks.push([
        '大屏 WS 同源可用，首帧是 snapshot 且字段齐',
        !!wsSnap &&
          wsSnap.type === 'snapshot' &&
          typeof wsSnap.total_recycled_kg === 'number' &&
          typeof wsSnap.total_carbon_kg === 'number' &&
          Array.isArray(wsSnap.recovery_points),
      ])
    }
  } finally {
    server.close()
  }
  let ok = true
  let skipped = 0
  for (const [name, pass] of checks) {
    if (pass === 'skip') {
      skipped++
      console.log(`~ ${name}（跳过：没有 dist 构建产物）`)
      continue
    }
    console.log(`${pass ? '✓' : '✗'} ${name}`)
    if (!pass) ok = false
  }
  if (skipped) console.log(`\n${checks.length - skipped} 项通过，${skipped} 项跳过（构建前端后再跑可覆盖）`)
  process.exit(ok ? 0 : 1)
}

if (SELFTEST) {
  await selftest()
} else {
  makeServer().listen(PORT, '0.0.0.0', () => {
    console.log(`塑链体验站：http://localhost:${PORT}（dist=${DIST}${UNAUTH ? '，匿名态' : ''}）`)
    if (UNAUTH) console.log('--unauth 已开：/recovery-points/near 会返回 401，用于验收「需要登录」提示')
  })
}
