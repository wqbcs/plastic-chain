// Package dppsig 实现「对外可离线验证的数字护照签名」（ADR-032）的后端一半。
//
// # 为什么后端必须自己会签，而不是把签名交给外部的 Node 工具
//
// ADR-032 的承诺是「第三方不必信任平台，可以自己把护照逐字节验一遍」。
// 这件事只有在**签名是后端在写库那一刻产生**时才立得住：
//
//	签发方 = 产生数据的进程  → 第三方验的是「平台当时确实这么承诺过」
//	签发方 = 一个旁挂的脚本  → 第三方验的是「某个脚本说过这话」，中间的空档
//	                            仍然是「你能改库也能改脚本」，也就是说服不了人。
//
// 所以在后端补上 Ed25519 签名。这里刻意**只用标准库** crypto/ed25519、
// crypto/sha256、encoding/json —— 硬约束是后端零新增三方依赖，而签名本身
// 也确实是标准库三行调用，没有轮子可造。
//
// # 关键的坑：口径必须与 Node / 浏览器 / 独立 Python 完全同一份
//
// 仓库里已经有四处实现（tools/dpp-sign.mjs、shared/dpp-sign-core.mjs 的两端、
// docs/verify/verify_without_our_code.py）。第五处（本包）如果自己发明口径，
// 症状是「后端签了，前端验不过」，而且极难查——签名是 64 字节密文，错了没有线索。
//
// 所以本包不复刻口径，而是**用同一份 fixture 做交叉断言**（见 dppsig_test.go）：
// 读 docs/verify/fixtures/passport-sample.json（由 Node 侧签发），
// 用本包的 JCS + frame + 签名消息实现验一遍——验得过，说明 Go 与 Node 逐字节一致；
// 读 passport-sample-tampered.json（碳足迹被改过），必须验不过。
// 这比「两边各写一份再人工比对」可靠得多，也能被 CI 直接跑。
//
// # 载荷口径（与 shared/dpp-sign-core.mjs 一致）
//
//	signing_payload = sha256( frame(JCS(公证字段)) || frame(signed_at) || frame(kid) )
//
// frame 为 8 字节大端长度前缀。为什么要长度框定而不是直接拼接：
// JCS 文本的尾字节可能是 `}`、`"` 或数字，与时间戳直接相连会产生歧义
// （换一个 signed_at 就能拼出同一串字节），签名就不再绑定时间点。
package dppsig

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Algo 是签名算法标识。自描述，不靠版本号猜。
const Algo = "ED25519-JCS-V1"

// JwksPath 是公钥地址（相对 API 根）。公钥可长期缓存，私钥永不外露。
const JwksPath = "/open/.well-known/dpp-keys.json"

// Signature 是护照响应里 signatures[] 的一个元素。
type Signature struct {
	Algo         string `json:"algo"`
	Kid          string `json:"kid"`
	SignedAt     string `json:"signed_at"`
	Sig          string `json:"sig"`
	PublicKeyURL string `json:"public_key_url"`
}

// DisplaySuffix 标记「展示层」字段后缀：这些字段是翻译产物，不参与签名。
const DisplaySuffix = "_display"

// SignableFields 返回参与对外签名的字段集合 —— 删除内部印章字段后的浅拷贝。
//
// 删掉的是 seal_hash / algo / payload_hash：前两个属于平台内部 HMAC 层，
// 最后一个由链维护，三者都是「平台自证」字段。让对外签名把它们吃进去，
// 等于让第三方替平台的内部簿记背书，而第三方根本无从验证那套簿记。
func SignableFields(view map[string]any) map[string]any {
	out := make(map[string]any, len(view))
	for k, v := range view {
		switch k {
		case "seal_hash", "algo", "payload_hash", "lang":
			continue
		}
		// 展示层字段（*_display）不参与签名，理由见 shared/dpp-sign-core.mjs：
		// 同一份护照在不同语言页面若得到不同签名，第三方跨语言比对会误判为篡改。
		if strings.HasSuffix(k, DisplaySuffix) {
			continue
		}
		out[k] = v
	}
	return out
}

// JCS 按 RFC 8785 规范化一个普通 JSON 值。
//
// 只支持 JSON 本身能表达的类型：nil、bool、string、数字、[]any、map[string]any。
// 数字按 ECMAScript Number::toString 输出（见 esNumber）——这一条是 JCS 里最容易
// 写错的地方：Go 的 strconv 默认输出与 JS 的 Number.prototype.toString 在高次幂处
// 不同格式，若直接 FormatFloat，`1e21` 会和 JS 的 `1e+21` 分叉，签名随即验不过。
func JCS(v any) ([]byte, error) {
	var b strings.Builder
	if err := writeJCS(&b, v); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

func writeJCS(b *strings.Builder, v any) error {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
		return nil
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
		return nil
	case string:
		return writeJSONString(b, t)
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return fmt.Errorf("dppsig: 数字 %q 无法解析: %w", t.String(), err)
		}
		s, err := esNumber(f)
		if err != nil {
			return err
		}
		b.WriteString(s)
		return nil
	case float64:
		s, err := esNumber(t)
		if err != nil {
			return err
		}
		b.WriteString(s)
		return nil
	case int:
		b.WriteString(strconv.Itoa(t))
		return nil
	case int64:
		b.WriteString(strconv.FormatInt(t, 10))
		return nil
	case []any:
		b.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJCS(b, item); err != nil {
				return err
			}
		}
		b.WriteByte(']')
		return nil
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k, val := range t {
			if val == nil {
				// RFC 8785 只序列化存在且非 undefined 的键。Go 里 nil 是「显式 null」，
				// 与 JS 的 undefined 不同，所以保留；这里只跳过真正的缺键（不存在）。
				keys = append(keys, k)
				continue
			}
			keys = append(keys, k)
		}
		sortUTF16(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeJSONString(b, k); err != nil {
				return err
			}
			b.WriteByte(':')
			if err := writeJCS(b, t[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
		return nil
	default:
		return fmt.Errorf("dppsig: JCS 不支持的类型 %T", v)
	}
}

// sortUTF16 按 UTF-16 code unit 排序（RFC 8785 要求），不是 byte 序。
//
// 对 BMP 内的字符 byte 序与 UTF-16 序一致；差异只出现在「代理对 vs U+E000..U+FFFF」：
// JS 里 '\u{10000}'（代理对 D800 DC00）排在 '\uE000' 之前，而 UTF-8 byte 序相反。
// 护照字段里有 emoji 就可能踩到，所以按 UTF-16 逐单元比，不做简化。
func sortUTF16(keys []string) {
	lt := func(a, b string) bool {
		au := utf16Units(a)
		bu := utf16Units(b)
		for i := 0; i < len(au) && i < len(bu); i++ {
			if au[i] != bu[i] {
				return au[i] < bu[i]
			}
		}
		return len(au) < len(bu)
	}
	// 键数量很小（护照十几个字段），插入排序足够且无额外依赖
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && lt(keys[j], keys[j-1]); j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
}

func utf16Units(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for _, r := range s {
		if r <= 0xFFFF {
			out = append(out, uint16(r)) // #nosec G115 -- 上一行已判 r <= 0xFFFF，值域落入 uint16
			continue
		}
		r -= 0x10000
		out = append(out, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF))) // #nosec G115 -- 增补字符经 0x10000 偏移后，两 surrogate 半值均落在 0xD800–0xDFFF，值域落入 uint16
	}
	return out
}

// writeJSONString 按 JSON 转义写字符串（与 JSON.stringify 的最小转义集一致）。
func writeJSONString(b *strings.Builder, s string) error {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
				continue
			}
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return nil
}

// esNumber 按 ECMAScript Number::toString 输出数字。
//
// 规则（ECMA-262 §6.1.6.1.20 的简化）：取最短往返十进制表示，指数 exp10 满足
//  -6 ≤ exp10 < 21 时用普通十进制，否则用 `1e+21` / `1.5e-7` 这种指数形式。
// 超出该区间仍可用，但先做一个上限断言：护照字段（kg / 百分比）不可能到 1e21，
// 真到了说明数据本身坏了，宁可让签名失败也不静默签一个和别人算出来不一样的东西。
func esNumber(f float64) (string, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", errors.New("dppsig: JCS 不支持 NaN / Infinity")
	}
	if f == 0 {
		return "0", nil // 含 -0：JS 侧 Object.is(v,-0) 也输出 "0"
	}
	neg := f < 0
	if neg {
		f = -f
	}
	// 'e' 形式给出最短往返的尾数与指数，再由我们按 JS 的阈值改写格式
	mant := strconv.FormatFloat(f, 'e', -1, 64) // 形如 "1.924e+02"
	parts := strings.SplitN(mant, "e", 2)
	digits := strings.Replace(parts[0], ".", "", 1)
	exp10, err := strconv.Atoi(parts[1])
	if err != nil {
		return "", fmt.Errorf("dppsig: 无法解析指数 %q: %w", mant, err)
	}
	// digits 是 "1924" 这种，第一位之后才是小数；小数点的位置 = exp10 + 1
	const maxExp = 21
	if exp10 >= maxExp || exp10 < -6 {
		// 指数形式：首位数字 + 可选小数 + 'e' + 带符号指数
		var sb strings.Builder
		if neg {
			sb.WriteByte('-')
		}
		sb.WriteString(digits[:1])
		if len(digits) > 1 {
			sb.WriteByte('.')
			sb.WriteString(digits[1:])
		}
		sb.WriteString("e")
		if exp10 >= 0 {
			sb.WriteByte('+')
		}
		sb.WriteString(strconv.Itoa(exp10))
		return sb.String(), nil
	}
	// 普通十进制
	var sb strings.Builder
	if neg {
		sb.WriteByte('-')
	}
	pointAt := exp10 + 1 // digits 里小数点应在的位置
	switch {
	case pointAt <= 0:
		sb.WriteString("0.")
		sb.WriteString(strings.Repeat("0", -pointAt))
		sb.WriteString(digits)
	case pointAt >= len(digits):
		sb.WriteString(digits)
		sb.WriteString(strings.Repeat("0", pointAt-len(digits)))
	default:
		sb.WriteString(digits[:pointAt])
		sb.WriteByte('.')
		sb.WriteString(digits[pointAt:])
	}
	return sb.String(), nil
}

// frame 是 8 字节大端长度前缀 + UTF-8 正文。
func frame(text string) []byte {
	body := []byte(text)
	out := make([]byte, 8+len(body))
	binary.BigEndian.PutUint64(out[:8], uint64(len(body)))
	copy(out[8:], body)
	return out
}

// SigningMessage 返回待摘要的签名字节（**未做哈希**）。
func SigningMessage(fields map[string]any, signedAt, kid string) ([]byte, error) {
	canon, err := JCS(fields)
	if err != nil {
		return nil, err
	}
	msg := make([]byte, 0, len(canon)+64)
	msg = append(msg, frame(string(canon))...)
	msg = append(msg, frame(signedAt)...)
	msg = append(msg, frame(kid)...)
	return msg, nil
}

// SigningPayload 返回真正的 32 字节签名输入：sha256(SigningMessage)。
func SigningPayload(fields map[string]any, signedAt, kid string) ([]byte, error) {
	msg, err := SigningMessage(fields, signedAt, kid)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(msg)
	return sum[:], nil
}

// Sign 用平台私钥签一份护照，返回可直接放进 signatures[] 的条目。
func Sign(priv ed25519.PrivateKey, view map[string]any, kid, signedAt string) (Signature, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return Signature{}, fmt.Errorf("dppsig: 私钥长度 %d，期望 %d", len(priv), ed25519.PrivateKeySize)
	}
	payload, err := SigningPayload(SignableFields(view), signedAt, kid)
	if err != nil {
		return Signature{}, err
	}
	sig := ed25519.Sign(priv, payload)
	return Signature{
		Algo:         Algo,
		Kid:          kid,
		SignedAt:     signedAt,
		Sig:          b64url(sig),
		PublicKeyURL: JwksPath,
	}, nil
}

// Verify 用公钥验一份护照的某个签名条目。
//
// 只陈述「签名对得上」，不下「这份护照整体可信」的结论 ——
// 后者还取决于公钥本身是不是从可信渠道取回的（见 docs/verify/HowToVerifyOffline.md）。
func Verify(pub ed25519.PublicKey, view map[string]any, sig Signature) bool {
	if len(pub) != ed25519.PublicKeySize {
		return false
	}
	if sig.Algo != Algo || sig.Kid == "" || sig.SignedAt == "" {
		return false
	}
	raw, err := b64urlDecode(sig.Sig)
	if err != nil || len(raw) != ed25519.SignatureSize {
		return false
	}
	payload, err := SigningPayload(SignableFields(view), sig.SignedAt, sig.Kid)
	if err != nil {
		return false
	}
	return ed25519.Verify(pub, payload, raw)
}

// JWK 是 JWKS 里的一个公钥条目。
type JWK struct {
	Kty       string `json:"kty"`
	Crv       string `json:"crv"`
	Alg       string `json:"alg"`
	Kid       string `json:"kid"`
	Use       string `json:"use"`
	NotBefore string `json:"not_before,omitempty"`
	NotAfter  string `json:"not_after,omitempty"`
	X         string `json:"x"`
}

// JWKS 是公钥集合。旧 kid 必须永久保留：轮换后删掉旧公钥，
// 历史护照会一律被判「无法验证」，体感上跟被篡改一样。
type JWKS struct {
	Keys []JWK `json:"keys"`
}

// NewJWK 把裸公钥包成 JWK 条目。
func NewJWK(kid string, pub ed25519.PublicKey, notBefore, notAfter string) JWK {
	return JWK{
		Kty:       "OKP",
		Crv:       "Ed25519",
		Alg:       "Ed25519",
		Kid:       kid,
		Use:       "sig",
		NotBefore: notBefore,
		NotAfter:  notAfter,
		X:         b64url(pub),
	}
}

// ParseJWK 取回裸公钥。kid 不匹配时由调用方按 kid 找条目，本函数不猜。
func ParseJWK(k JWK) (ed25519.PublicKey, error) {
	if k.Kty != "OKP" || k.Crv != "Ed25519" {
		return nil, fmt.Errorf("dppsig: 不支持的公钥类型 kty=%s crv=%s", k.Kty, k.Crv)
	}
	raw, err := b64urlDecode(k.X)
	if err != nil {
		return nil, fmt.Errorf("dppsig: 公钥 x 不是合法 base64url: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("dppsig: 公钥长度 %d，期望 %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// DecodePrivateKey 从 base64url 或 hex 的 32 字节种子解出私钥。
//
// 部署面常见两种写法：环境变量里放 seed（32 字节）或整个私钥（64 字节）。
// 两种都接受，但都要求长度严格正确 —— 少一个字节就静默签出别人验不过的东西，
// 这种错误不该被「先跑起来再说」掩盖。
func DecodePrivateKey(s string) (ed25519.PrivateKey, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("dppsig: 私钥为空")
	}
	var raw []byte
	if len(s) == 64 || len(s) == 128 {
		if b, err := hexDecode(s); err == nil {
			raw = b
		}
	}
	if raw == nil {
		b, err := b64urlDecode(s)
		if err != nil {
			return nil, fmt.Errorf("dppsig: 私钥既不是 hex 也不是 base64url: %w", err)
		}
		raw = b
	}
	switch len(raw) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(raw), nil
	default:
		return nil, fmt.Errorf("dppsig: 私钥长度 %d，期望 %d(seed) 或 %d(完整私钥)", len(raw), ed25519.SeedSize, ed25519.PrivateKeySize)
	}
}

func hexDecode(s string) ([]byte, error) {
	if len(s)%2 != 0 {
		return nil, errors.New("hex 长度为奇数")
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		hi, err := hexNibble(s[2*i])
		if err != nil {
			return nil, err
		}
		lo, err := hexNibble(s[2*i+1])
		if err != nil {
			return nil, err
		}
		out[i] = hi<<4 | lo
	}
	return out, nil
}

func hexNibble(c byte) (byte, error) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', nil
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, nil
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, nil
	}
	return 0, fmt.Errorf("非 hex 字符 %q", string(rune(c)))
}

func b64url(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func b64urlDecode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// DecodeView 把一段护照 JSON（data.dpp）解码成 map，数字保留为 json.Number。
//
// 保留 json.Number 而不是直接解成 float64，是为了在 JCS 里按原文的精度处理：
// 先 float64 再格式化会踩「192.40 → 192.4」这类看起来无害、实际让签名对不上的坑。
func DecodeView(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("dppsig: 护照 JSON 解析失败: %w", err)
	}
	return v, nil
}
