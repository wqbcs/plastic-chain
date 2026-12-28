package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 分享链接出码端点是公开的：它既要能出图，也不能变成「任意二维码生成器」。
// 三条边界必须同时成立：缺内容拒绝、非 http(s) 拒绝、非本平台 /share/ 路径拒绝。
func TestQRHandler_GenerateLinkQR(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewQRHandler(nil)

	cases := []struct {
		name    string
		content string
		status  int
	}{
		{"空内容", "", http.StatusBadRequest},
		{"非绝对地址", "/share/carbon/abc", http.StatusBadRequest},
		{"javascript 伪协议", "javascript:alert(1)", http.StatusBadRequest},
		{"超长内容", "https://x.example/share/carbon/" + string(bytes.Repeat([]byte("a"), 600)), http.StatusBadRequest},
		{"外部站点路径", "https://evil.example/promo", http.StatusForbidden},
		{"本平台分享链接", "https://x.example/share/carbon/abc123", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/open/qr/share-link", nil)
			q := c.Request.URL.Query()
			if tc.content != "" {
				q.Set("content", tc.content)
			}
			c.Request.URL.RawQuery = q.Encode()

			h.GenerateLinkQR(c)

			require.Equal(t, tc.status, w.Code, "body=%s", w.Body.String())
			if tc.status == http.StatusOK {
				assert.Equal(t, "image/png", w.Header().Get("Content-Type"))
				// PNG magic：出的是图，不是一段 JSON 错误体
				require.True(t, bytes.HasPrefix(w.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}))
				assert.Contains(t, w.Header().Get("Cache-Control"), "max-age")
			}
		})
	}
}
