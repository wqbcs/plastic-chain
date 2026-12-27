# ADR-032: 离线可验证的对外签名（双签演进）

## 状态：提议（待决策）
## 日期：2026-12-27
## 主题：在保留 HMAC 链的前提下，增加可被第三方独立验证的签名

---

## 上下文

现网印章是 `HMAC-SHA256-CHAIN-V1`（`backend/pkg/certseal`）：服务端密钥 + 长度框定载荷 +
`prev_seal` 链。它回答三件事，且回答得很好：

1. 这一行内容与公示的 `payload_hash` 是否一致（无密钥 sha256）；
2. 这一行是不是平台签发的（HMAC，密钥不在库里）；
3. 有没有人删行、插行、换顺序（链）。

这套设计挡的是「改库」。它的边界也很清楚：**验证必须问平台**。
密钥只在服务端，任何第三方（监管、品牌方、回收商、消费者）想核一个批次，
都只能调 `/open/cert/chain/dpp/:batch/verify` 拿到 `valid: true`，然后选择相信这个返回值。

对内部对账，这够用；对「可信溯源」这个价值主张，这是个缺口：

- 平台说自己没问题，是自证。数据库被改、服务被接管、甚至只是配错一个环境变量，
  对外表现都是「一切有效」。
- DPP 类法规要求的机器可读 + 第三方可核，隐含前提是验证者不必信任签发者。
- 竞品的差异点往往就在这：谁的凭证能被别人的系统独立校验。

一句话：现在的印章能防「改库」，防不了「不信任平台」。

---

## 决策（提议）

保留 HMAC 链不动，**增加一层对外签名**，两者职责分开：

| 层 | 算法 | 密钥 | 回答的问题 | 谁验 |
| --- | --- | --- | --- | --- |
| 内部完整性 | HMAC-SHA256 + 链（现状） | 服务端密钥 | 库内某行被改 / 被删 / 被换序 | 平台自己 |
| 对外可验证 | Ed25519 over JCS 规范化载荷 | 签名私钥（对外公钥公开） | 这份护照在某时刻确实是该签发方签的 | 任何人，离线 |

为什么不是「把 HMAC 换成 Ed25519」：链式结构需要按写入顺序递推 `prev_seal`，
而对外签名只需要对「某个不可变载荷 + 时间点」做一次非对称签名。
链只能在库内维护，签名可以随凭证带走。两者不是替代关系，删掉链会丢掉防删除能力。

### 载荷与格式

- 规范化：RFC 8785（JCS）序列化护照公开字段，避免「同一份数据两种字节」。
- 签名载荷 = `sha256(JCS(passport_public_fields) || signed_at || kid)`，
  用 Ed25519 签名，输出 base64url。
- 响应新增 `signatures: [{ algo: "ED25519-JCS-V1", kid, signed_at, sig, public_key_url }]`。
- `seal_algo` 保持不变（它描述的是内部印章）。历史记录只有 HMAC，消费者据
  `signatures` 是否存在决定能否离线验 —— **不伪造历史签名**。

### 密钥分层与发布

- 离线根公钥（长期，写在文档与仓库里）→ 签发轮换用的签名密钥（KMS/HSM 或
  受控密钥文件），`kid` 标识版本。
- 公钥发布：`GET /api/v1/open/.well-known/dpp-keys.json`（JWKS 风格，含 `kid`、
  `not_before`、`not_after`、公钥）。公钥可长期缓存，私钥永不外露。
- 旧 `kid` 的公钥永久保留，否则历史凭证会被判为「无法验证」——
  那和篡改在用户体验上是同一件事。

### 兼容

- 旧记录：只有 HMAC，`signatures` 为空 → 前端显示「仅平台可验（历史记录）」。
- 新记录：双签。前端优先展示「可离线验证」，并给出公钥地址。
- 算法标识走 `algo` 字段自描述，不靠版本号猜。

---

## 后果

### 正面

- 第三方可离线校验，不再单点信任平台。
- 对外签名与内部链分离，任一层出问题不牵连另一层。
- 标准库即可实现（Go `crypto/ed25519`、Node `crypto.sign('ed25519')`），零新增三方依赖。

### 负面

- 密钥运维成为新责任：轮换、吊销、历史公钥留存。做不好会比不做更糟。
- 凭证体积增加（单条签名 ~120 字节 base64）。
- 历史数据双轨，前端要处理「可离线验 / 仅平台可验」两种状态。
- 演示站需要同步实现，否则体验站与真实行为不一致（对体验站来说这是硬约束）。

---

## 影响面（若采纳）

1. `backend/pkg/certseal`：抽出 `Signer` 接口（`Sign(payload) (sig, kid, err)`），
   HMAC 与 Ed25519 各一个实现；现有测试保持通过。
2. `backend/pkg/certseal` 或新包 `pkg/dppsign`：JCS 规范化 + 验签函数。
3. `batch_passport_handler.go`：返回 `signatures[]`；新增 JWKS 端点。
4. `frontend-mini-program`：护照页显示可离线验证状态 + 公钥地址；
   `utils/dppProbe.js` 增加第四态（`offline_verifiable`）。
5. `tools/demo-server.mjs` + `tools/dpp-seal.mjs`：体验站同步双签，
   并提供 `tools/verify-offline.mjs` —— 只给公钥和护照 JSON，不访问任何接口。
6. 契约测试：篡改载荷后离线验签必须失败；kid 不存在时必须给「无法验证」而非「有效」。

## 验收标准

- `node tools/verify-offline.mjs --passport <file> --jwks <file>` 在断网、不调用任何
  服务端接口的前提下，对正常态输出「签名有效」，对篡改过的载荷输出「签名无效」。
- 篡改 `signed_at`、改一个字节的载荷、换 kid，三种情况全部失败。
- 现有 HMAC 链的测试、`demo-server --selftest`、C 端全量测试保持全绿。

## 备选方案与否决理由

| 方案 | 结论 |
| --- | --- |
| 只导出「载荷 + HMAC + 密钥」让人自验 | 否决。给出密钥等于给出伪造能力 |
| 改用哈希链 + 可信时间戳（RFC 3161 TSA） | 部分可行，但引入外部 TSA 依赖与费用，且仍需信任 TSA。可作为第二阶段的补充，不是第一步 |
| 不做，接受单点信任 | 可行但要写进文档明说。当前文档没有明说，属于「讲了可信但没讲清边界」 |

## 需要谁决定

这是产品/合规口径，不只是技术选择：
**对外是否承诺「第三方可离线验证」**。若承诺，本 ADR 转「已接受」并进入实施；
若不承诺，应在对外材料里把「验证需通过平台接口」写明，避免被当成可独立核验。

## 实现状态（体验站，2026-12-27）

状态仍为「提议」——「对外是否承诺第三方可离线验证」是产品/合规决策，未在此代决。
但**演示站已按本 ADR 的建议做法落地并实测**，供决策时对照：

| 层 | 位置 | 作用 |
| --- | --- | --- |
| 共用内核 | `shared/dpp-sign-core.mjs` | JCS 规范化、长度框定、base64url、裸公钥包 SPKI。**签名/验签的唯一口径**，Node 与浏览器同吃一份 |
| 签发 | `tools/dpp-sign.mjs`（Ed25519，演示密钥 `tools/dpp-demo-key.json`） | 演示站双签：HMAC 管库内完整性，Ed25519 管「第三方可验」 |
| 第三方离线验 | `tools/verify-offline.mjs --passport=<file>` | 断网可验，`--selftest` 7 条契约（正常/改一字节/改时间点/换 kid/键序变仍有效/无签名/算法不认识） |
| 服务端 | `tools/demo-server.mjs` | 签发快照在篡改演示**之前**冻结（否则会给改库者补签）；输出 `signatures[]` 与 JWKS |
| C 端 | `utils/dppProbe.js` + `utils/dppVerifyClient.js` + `pages/DPPScan.vue` | 第四态展示 + 「本机验一遍」：在自己设备上用 WebCrypto 重算并验签 |

实测（同一份签名、同一份公钥）：

- 8112 正常态 → 页面「本机验证通过」；`verify-offline` 判「签名有效」；
- 8113 篡改态（库内碳足迹 192.40 → 577.20）→ 页面「本机验证不通过」；
  `verify-offline` 判「签名无效」。两者结论一致，且都不需要问平台。

两个落地时踩到的坑，写在这里以免重复：

1. **长度框定不能省**：ADR 写的是三段直接拼接，但 JCS 文本尾字节不可控，
   与时间戳直接相连会产生歧义（换一个 `signed_at` 能拼出同一串字节），签名就不再绑定时间点。
2. **签名与验签的字段集合只能有一处定义**：两侧各写一份「删哪些字段」，
   迟早一边删三个一边删两个，症状是「签了却验不过」，极难查。已收敛到 `signableFields`。

C 端口径（对抗性审查后定）：前端**只报自己算出来的结论**，绝不在 WebCrypto 缺失时
把「这台设备验不了」说成「验证通过」；公钥取不到时说「缺材料」，不暗示护照有问题。

### 后端（Go）落地：`backend/pkg/dppsig`（2026-12-27）

上面那张表里，签发方一直是演示脚本。这在演示站够用，在真实系统里站不住：
若签名由旁挂脚本产生，第三方验的其实是「某个脚本说过这话」——库能被改，
脚本也能被改，中间那段空档没有关掉。所以补上后端自己签。

| 层 | 位置 | 作用 |
| --- | --- | --- |
| 算法内核 | `backend/pkg/dppsig`（**只用标准库** `crypto/ed25519`、`crypto/sha256`） | JCS（RFC 8785）、8 字节大端长度框定、`signableFields`、Sign/Verify、JWK/JWKS |
| 密钥环 | `dppsig.KeyRing` + `DPP_SIGN_KEY` / `DPP_SIGN_KID` / `DPP_SIGN_RETIRED_KEYS` | 三档语义：全空=未启用、配齐=正常签、只配一半=**启动失败** |
| 公钥公示 | `GET /api/v1/open/.well-known/dpp-keys.json`（`internal/handler/dp_keys.go`） | **免密钥**、裸 JWKS（不是本站信封）、`Cache-Control: max-age=300`、`Access-Control-Allow-Origin: *` 且去掉 `Allow-Credentials`（两者并存会被浏览器整体拒绝） |
| 护照签发 | `internal/service/batch_passport_service.go` `refreshDPPSignature` | 在**内容定稿那一刻**签一次并写进 `dpp_signatures` 列；读取时从库里读，不现算；未启用时不出现 `signatures` 字段 |

两处口径决策，写在这里免得后人改回去：

1. **签名必须落库，不能在读取时现算。**
   现算的致命处：改库之后下一次请求会自动得到一份与改后内容匹配的新签名，
   签名就从「平台当时的承诺」退化成「平台此刻愿意签的话」——第三方越是认真验，
   被糊弄得越是彻底。落库之后，改库不会带来新签名，一验就露（契约测试
   `TestDatabaseTamperDoesNotRenewSignature` 守这一条）。
   内容发生实质变化（DONE → SHIPPED、合规字段补齐）时由 service 重签并覆盖；
   历史防篡改由 HMAC 哈希链负责，签名只负责「这份内容 + 这个时刻是平台承诺过的」。
2. **展示层字段（`*_display`）与 `lang` 不参与签名。**
   它们是翻译产物与响应元信息，不是数据承诺。若不排除，同一份护照在中文页与
   英文页会得到两份不同签名，第三方做跨语言比对会把「正常本地化」判成「内容被改」——
   那不是严谨，是制造假警报。承诺的是数字与主体，不是它此刻被翻成了哪种语言。
3. **裁剪视图（`?view=consumer/recycler`）不挂签名。**
   它清掉了大量被签字段，那份 JSON 本来就没有对应签名。此时不挂 `signatures`，
   而是给出 `signatures_omitted` 说明该怎么验，避免第三方拿着一份注定验不过的
   JSON 误判为「护照被篡改」。
4. **未启用时返回 404 而不是空 `keys`。**
   空 `keys` 在第三方工具里表现成「配置事故」，404 + 一句说明才是准确的能力声明；
   C 端据此如实退化成「仅平台可验」。同理，护照响应里**不出现**空的 `signatures: []`。

### 联合验证（S29）必须报签名层

`GET /api/v1/open/cert/chain/dpp/:batch_no/verify` 此前只报 seal / eidas / content，
`valid = seal_valid && content_valid` —— 第三方拿到 `valid:true` 会以为护照整体可信，
而对外签名压根没被验过。这是「接口替架构说假话」的另一面：界面在展示「对外可验」，
接口却在漏报签名层。

现在该端点返回 `signature` / `signature_state` / `signature_kid` / `signature_signed_at`，
四态与 eIDAS 同一套哲学：`valid` / `invalid` / `absent`（历史护照）/
`not_configured`（本部署没配密钥）/ `unknown_kid`。只有 `invalid`
（签名存在但与当前内容对不上）会直接令 `valid=false`；其余如实列出，
不冒充通过，也不越权判成伪造。

验证方式（不依赖 MySQL，`go test` 即可复现）：

- `backend/pkg/dppsig` 单测**直接验 Node 签出来的 `docs/verify/fixtures/passport-sample.json`**
  —— 验得过即证明 Go 与 Node 口径逐字节一致（差一个字节必然失败）；
  篡改版必须验不过；改 `signed_at` / 换 `kid` 必须验不过。
- `internal/contract_r12` 用 sqlite 内存库跑**真实 gin 路由**：
  护照响应带签名且用响应里那份 `dpp` 验得过、用**公示的公钥**验得过、
  带 `Accept-Language: en-US` 后仍验得过、改一个字段验不过、未配置时不出现 `signatures`。
  （此前「后端无法验证所以不开工」的判断，在有了 sqlite 契约测试后不再成立。）
