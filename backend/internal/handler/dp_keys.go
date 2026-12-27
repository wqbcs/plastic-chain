package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/plastic-chain/backend/pkg/dppsig"
)

// DPKeysHandler 对外公示护照签名公钥（ADR-032）。
//
// # 为什么这件事必须在后端做，而且必须是裸 JWKS
//
// 「第三方不必信任平台」只有在**第三方自己能拿到公钥并自己验**时才成立。
// 公钥从哪来？必须是平台对外公示的地址，且这个地址本身要能被不登录、无密钥地读
// —— 否则等于「想验先签合同」，承诺就不成立。
//
// 返回体刻意是**裸 JWKS**（`{"keys":[...]}`）而不是本站 API 的
// `{"code":0,"message":"ok","data":...}` 信封：消费方是第三方验证工具
// （Node / 浏览器 WebCrypto / 独立 Python 脚本），它们认的是 JWKS 标准形状。
// 让第三方为一个内部信封写适配层，是把「不方便」当成了护城河。
//
// # 未启用时返回 404，而不是空 keys
//
// 空 keys 在第三方工具里表现成「公钥集合为空，无法验证」—— 与「这台机器没启用
// 对外签名」看起来一样，但语义模糊：前者会被误读成配置事故。
// 404 + 一句 explain 让调用方（含 C 端护照页）明确退化成「仅平台可验」。
type DPKeysHandler struct {
	ring *dppsig.KeyRing
}

// NewDPKeysHandler 构造处理器。ring 可以为 nil（表示本部署未启用对外签名）。
func NewDPKeysHandler(ring *dppsig.KeyRing) *DPKeysHandler {
	return &DPKeysHandler{ring: ring}
}

// JWKS 处理 GET /open/.well-known/dpp-keys.json。
func (h *DPKeysHandler) JWKS(c *gin.Context) {
	if h.ring == nil || !h.ring.Enabled() {
		// 如实说未启用。这不是错误页，而是一个明确的能力声明。
		c.JSON(http.StatusNotFound, gin.H{
			"code":    http.StatusNotFound,
			"message": "offline signature not enabled in this deployment",
			"data":    nil,
		})
		return
	}
	// 公钥可缓存，但不能长到「轮换完了几小时第三方还在用旧公钥」：
	// 5 分钟足够挡住扫描型滥用，也让一次轮换在一个咖啡的时间内生效。
	c.Header("Cache-Control", "public, max-age=300")
	// 全局 CORS 中间件只放行后台域名，且带 Allow-Credentials: true。
	// 公钥是公开信息，第三方验证脚本可能从任意站点发起请求 —— 这里改成 `*`
	// 并**去掉** Allow-Credentials：两者同时存在时浏览器会直接拒绝整个响应
	// （凭证模式下不允许通配来源），那样「第三方可自行验签」就只在 curl 里成立。
	c.Writer.Header().Del("Access-Control-Allow-Credentials")
	c.Header("Access-Control-Allow-Origin", "*")
	c.PureJSON(http.StatusOK, h.ring.JWKS())
}
