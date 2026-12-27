# 怎么自己验证一批塑链护照（不需要相信平台，也不需要相信我们的工具）

这份文档写给**采购方 / 审计方 / 媒体 / 第三方开发者**：你手上有一批货，
想确认它页面上的碳足迹数字确实是签发时写下的、之后没人改过。
你不需要平台给你一个「已验证」的绿章，你需要自己算一遍。

## 三步

```bash
# 1) 取凭证（接口原样返回，含 dpp 字段与 signatures[]）
curl -s http://<体验站地址>/api/v1/open/cert/chain/dpp/SL2026PET001 > passport.json

# 2) 取公钥集（公钥可长期缓存，可随凭证一起带走）
curl -s http://<体验站地址>/api/v1/open/.well-known/dpp-keys.json > jwks.json

# 3) 验（本项目提供的 Node 工具，不访问任何接口）
node tools/verify-offline.mjs --passport=passport.json --jwks=jwks.json
```

正常态输出 `✓ 签名有效`、退出码 `0`；把 `carbon_footprint_kg` 改一个字节后
输出 `✗ 签名无效`、退出码 `1`。

## 但「我们的工具」也只是我们的代码

所以这里还有一份**故意不复用本项目任何代码**的实现：
`docs/verify/verify_without_our_code.py`。它只用 Python 标准库
（`json` / `hashlib`，连 openssl 都不用），自己实现了 JCS 规范化、长度框定、
SHA-256 与 Ed25519 验签（RFC 8032 参考实现）。

```bash
python docs/verify/verify_without_our_code.py passport.json jwks.json
# ✓ 签名有效：字段、时间点、签发密钥(demo-2026-12)都对得上   （退出码 0）
```

实测三方结论一致：Node 工具、页面上的「本机验一遍」（浏览器 WebCrypto）、
以及这份独立 Python 实现，对同一份凭证给出同一个答案。

## 算法规格（自己实现照这个来）

```
SIG_ALGO = "ED25519-JCS-V1"

signable_fields = dpp 去掉 seal_hash / algo / payload_hash / lang
                  以及所有以 _display 结尾的字段
                  （印章字段属平台内部簿记；lang 是响应元信息；
                    *_display 是翻译产物 —— 承诺的是数字与主体，
                   不是这份 JSON 此刻被翻成了哪种语言）

message = frame(JCS(signable_fields))
        ‖ frame(signatures[0].signed_at)
        ‖ frame(signatures[0].kid)

signing_payload = SHA-256(message)          # 32 字节，Ed25519 的 message
signature       = Ed25519_sign(priv, signing_payload)   # base64url，无填充

frame(x) = uint64_be(len(utf8(x))) ‖ utf8(x)
JCS      = RFC 8785：键按 UTF-16 code unit 升序、数字用最短往返表示、字符串按 JSON 转义
公钥      = jwks.keys[] 里 kid 相同的那个 OKP/Ed25519 key，x 为 32 字节裸公钥(base64url)

> 签名是与内容**一起落库**的（不是每次请求现算）。所以：签名验得过 ⇒ 这份内容
> 自签发那一刻起没被改动过。若验不过，先排除「你拿的是裁剪视图（?view=consumer）」
> 这种情形 —— 裁剪视图会清掉被签字段，服务端而是以 `signatures_omitted` 明示。
```

三个容易踩的点，写清楚以免你实现时也对不上：

1. **frame 不能省**。ADR 早期草案写的是三段直接拼接，但 JCS 文本的尾字节可能是
   `}`、`"`、数字，与时间戳直接相连会产生歧义（换一个 `signed_at` 能拼出同一串
   字节），签名就不再绑定时间点。
2. **删字段的清单只有一份**。签名侧删 3 个、验签侧删 2 个，就会「签了却验不过」，
   而且两边各自的测试都是绿的。本项目用一个共享内核强制这件事
   （`shared/dpp-sign-core.mjs`，并有门禁 `scripts/check_sign_core_single_source.mjs` 守着）。
3. **Ed25519 签的是那 32 字节摘要**，不是原始 JSON 文本。

## 常见问题

**Q：凭证里没有 `signatures[]`（空数组）怎么办？**
A：说明这份记录签发于对外签名上线之前（历史记录）。它仍然有平台内部 HMAC 印章，
但**只有平台能验**。页面会如实写「仅平台可验」，不会假装可离线验证。

**Q：`kid` 在公钥集里找不到？**
A：这是「无法验证」，不是「签名无效」——一个是「我手上的公钥不够新」，
一个是「有人改了」。平台承诺旧 kid 的公钥长期保留，因此换密钥不会让旧凭证失效。

**Q：`unknown_kid` 和 `bad_signature` 有什么区别？**
A：前者表示材料不足（缺公钥），后者表示材料齐全但算不对（内容被改过）。
把前者说成后者，等于替一次断网判了假货。

## 已验证的事实（2026-12-27，体验站）

| 场景 | 结论 |
| --- | --- |
| `SL2026PET001` 正常态 | 三方实现均判「签名有效」 |
| 同批次把碳足迹 192.40 改成 192.50 | 三方实现均判「签名无效」 |
| `SL2025PPW004`（历史记录，无签名） | 页面「仅平台可验」，不给「本机验一遍」按钮 |
| `SL2025HDPE005`（旧密钥 `demo-2025-06` 签发） | 用历史公钥仍验通，页面「本机验证通过」 |
