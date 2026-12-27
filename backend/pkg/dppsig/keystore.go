package dppsig

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// KeyRingConfig 是一次部署的签名密钥配置。
//
// # 为什么「未配置」必须是一等状态，而不是一个空字符串
//
// 本项目的原则是：能力缺失时要**如实说缺失**，不能让界面上浮现一个看似有效的
// 保护。所以 KeyRing 允许为空（未启用对外签名），此时 Sign 会返回明确错误、
// JWKS 端点会返回 404 语义，而不是返回一份空 keys 让第三方误判「平台没有公钥」。
type KeyRingConfig struct {
	// PrivateKey 当前签名私钥：base64url 或 hex，32 字节 seed 或 64 字节完整私钥。
	// 空表示本部署未启用对外签名。
	PrivateKey string
	// Kid 当前密钥标识。空表示未启用。
	Kid string
	// NotBefore / NotAfter 当前公钥的有效期（RFC3339，可为空）。
	NotBefore string
	NotAfter  string
	// RetiredKeys 已退役公钥的 JSON 数组（[]JWK）。
	//
	// 语义是「必须永久保留」：轮换后删掉旧公钥，历史护照会一律被判无法验证，
	// 用户体感跟「护照被篡改」一样——把一次正常的运维动作变成了一次信任事故。
	// 这里不做「自动从旧私钥推导」的花活：退役密钥的私钥本来就该销毁，
	// 能推导出来意味着它还活着。
	RetiredKeys string
}

// KeyRing 是可签名的密钥环：当前私钥 + 对外公示的公钥集合。
type KeyRing struct {
	kid  string
	priv ed25519.PrivateKey
	jwks JWKS
}

// NewKeyRing 按配置构造密钥环。未配置私钥时返回 (nil, nil) —— 调用方据此走
// 「如实说未启用」的分支，而不是当成错误崩掉。
func NewKeyRing(cfg KeyRingConfig) (*KeyRing, error) {
	kid := strings.TrimSpace(cfg.Kid)
	secret := strings.TrimSpace(cfg.PrivateKey)
	if secret == "" || kid == "" {
		if secret != "" && kid == "" {
			// 配了私钥却没配 kid：这不是「未启用」，而是配了一半。
			// 若静默当成未启用，运维会以为签名开着，实际一直没签 —— 正是本项目要剿的静默坏。
			return nil, errors.New("dppsig: 配置了私钥但缺 kid，签名无法标识密钥版本")
		}
		return nil, nil
	}
	priv, err := DecodePrivateKey(secret)
	if err != nil {
		return nil, err
	}
	pub, ok := priv.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("dppsig: 私钥无法导出公钥")
	}
	keys := []JWK{NewJWK(kid, pub, cfg.NotBefore, cfg.NotAfter)}
	retired := strings.TrimSpace(cfg.RetiredKeys)
	if retired != "" {
		var old []JWK
		if err := json.Unmarshal([]byte(retired), &old); err != nil {
			return nil, fmt.Errorf("dppsig: 退役公钥 JSON 解析失败: %w", err)
		}
		for _, k := range old {
			if k.Kid == kid {
				// 同一个 kid 出现两次，第三方按 kid 取公钥时就会取到不确定的那个。
				return nil, fmt.Errorf("dppsig: 退役公钥里重复出现当前 kid=%s", kid)
			}
			if _, err := ParseJWK(k); err != nil {
				return nil, fmt.Errorf("dppsig: 退役公钥 kid=%s 不可用: %w", k.Kid, err)
			}
			keys = append(keys, k)
		}
	}
	return &KeyRing{kid: kid, priv: priv, jwks: JWKS{Keys: keys}}, nil
}

// Enabled 报告本进程是否真的会签。false 时 JWKS 端点应返回 404。
func (k *KeyRing) Enabled() bool { return k != nil }

// Kid 返回当前密钥标识。
func (k *KeyRing) Kid() string {
	if k == nil {
		return ""
	}
	return k.kid
}

// Sign 用当前私钥签一份护照。
func (k *KeyRing) Sign(view map[string]any, signedAt string) (Signature, error) {
	if k == nil {
		return Signature{}, errors.New("dppsig: 本部署未配置对外签名密钥")
	}
	return Sign(k.priv, view, k.kid, signedAt)
}

// JWKS 返回对外公示的公钥集合（当前 + 退役）。
func (k *KeyRing) JWKS() JWKS {
	if k == nil {
		return JWKS{Keys: []JWK{}}
	}
	out := JWKS{Keys: make([]JWK, len(k.jwks.Keys))}
	copy(out.Keys, k.jwks.Keys)
	return out
}

// Verify 用环内公钥验证一条签名条目 —— 包含**退役** kid。
//
// 为什么要含退役：护照是长期凭证，旧 kid 签过的护照在密钥轮换之后依然要能被
// 验通过。若验证只认当前 kid，轮换那一刻全量历史护照会集体「验不过」，
// 用户体感等同于「护照被篡改」——那是信任事故，不是运维动作。
func (k *KeyRing) Verify(view map[string]any, sig Signature) bool {
	if k == nil {
		return false
	}
	for _, j := range k.jwks.Keys {
		if j.Kid != sig.Kid {
			continue
		}
		pub, err := ParseJWK(j)
		if err != nil {
			return false
		}
		return Verify(pub, view, sig)
	}
	// 未知 kid：不是「验过了」，也不能说「被篡改」——如实报「这个 kid 我不认识」。
	// 调用方据 KnowsKid 区分这两种情况。
	return false
}

// KnowsKid 报告环内是否公示过该 kid（含退役）。
func (k *KeyRing) KnowsKid(kid string) bool {
	if k == nil {
		return false
	}
	for _, j := range k.jwks.Keys {
		if j.Kid == kid {
			return true
		}
	}
	return false
}
