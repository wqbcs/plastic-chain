// Package wechat 提供微信小程序登录的官方 code2session 交换。
//
// 只实现登录必需的最小面：code -> openid/unionid/session_key。不引入第三方
// WeChat SDK——官方协议是一个带四个查询参数的 GET，自实现比引入供应链依赖
// 更可控（也避免 AGPL/许可证风险）。
//
// 安全约束：
//   - appid/secret 只出现在服务端，绝不返回给客户端；
//   - session_key 不写入日志、不返回给前端；
//   - 微信返回 errcode != 0 时按「凭证无效」处理，不重试、不降级。
package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultEndpoint = "https://api.weixin.qq.com/sns/jscode2session"

// ErrInvalidCode 表示微信明确拒绝了该 code（过期、伪造、已使用等）。
// 调用方应把它映射为 401，而不是 500。
var ErrInvalidCode = errors.New("invalid wechat login code")

// Session 是 code2session 的响应。
type Session struct {
	OpenID     string
	UnionID    string
	SessionKey string
}

// Client 是 code2session 的最小客户端。
type Client struct {
	AppID     string
	AppSecret string
	// Endpoint 可被测试替换；默认使用微信官方地址。
	Endpoint   string
	HTTPClient *http.Client
}

// NewClient 构造一个带超时的官方客户端。空 appid/secret 由配置层拒绝，
// 这里不重复校验，避免出现两套真相。
func NewClient(appID, appSecret string) *Client {
	return &Client{
		AppID:      appID,
		AppSecret:  appSecret,
		Endpoint:   defaultEndpoint,
		HTTPClient: &http.Client{Timeout: 8 * time.Second},
	}
}

// Exchange 用一次性 code 换取用户标识。
func (c *Client) Exchange(ctx context.Context, code string) (*Session, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("%w: empty code", ErrInvalidCode)
	}

	q := url.Values{}
	q.Set("appid", c.AppID)
	q.Set("secret", c.AppSecret)
	q.Set("js_code", code)
	q.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("build wechat code2session request: %w", err)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("wechat code2session request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read wechat code2session response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wechat code2session http status %d", resp.StatusCode)
	}

	var payload struct {
		OpenID     string `json:"openid"`
		UnionID    string `json:"unionid"`
		SessionKey string `json:"session_key"`
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode wechat code2session response: %w", err)
	}
	if payload.ErrCode != 0 {
		return nil, fmt.Errorf("%w: errcode=%d errmsg=%s", ErrInvalidCode, payload.ErrCode, payload.ErrMsg)
	}
	if payload.OpenID == "" {
		return nil, fmt.Errorf("%w: response has empty openid", ErrInvalidCode)
	}

	return &Session{
		OpenID:     payload.OpenID,
		UnionID:    payload.UnionID,
		SessionKey: payload.SessionKey,
	}, nil
}
