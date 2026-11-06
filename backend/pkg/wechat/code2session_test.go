package wechat

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := NewClient("appid-test", "secret-test")
	c.Endpoint = srv.URL
	return c
}

func TestExchangeSuccess(t *testing.T) {
	var gotQuery string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"openid":"o-123","unionid":"u-456","session_key":"sk"}`))
	})

	session, err := c.Exchange(context.Background(), "code-1")
	if err != nil {
		t.Fatalf("Exchange returned error: %v", err)
	}
	if session.OpenID != "o-123" || session.UnionID != "u-456" || session.SessionKey != "sk" {
		t.Fatalf("unexpected session: %+v", session)
	}
	if gotQuery == "" {
		t.Fatal("expected appid/secret/js_code/grant_type query")
	}
}

func TestExchangeRejectsWeChatErrcode(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":40029,"errmsg":"invalid code"}`))
	})

	_, err := c.Exchange(context.Background(), "bad-code")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("expected ErrInvalidCode, got %v", err)
	}
}

func TestExchangeRejectsEmptyOpenID(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"openid":""}`))
	})

	_, err := c.Exchange(context.Background(), "code")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("expected ErrInvalidCode for empty openid, got %v", err)
	}
}

func TestExchangeRejectsHTTPFailure(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})

	_, err := c.Exchange(context.Background(), "code")
	if err == nil {
		t.Fatal("expected error on HTTP 502")
	}
	if errors.Is(err, ErrInvalidCode) {
		t.Fatal("HTTP failure is an availability problem, not an invalid code")
	}
}

func TestExchangeRejectsEmptyCodeBeforeNetwork(t *testing.T) {
	called := false
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})

	_, err := c.Exchange(context.Background(), "   ")
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("expected ErrInvalidCode, got %v", err)
	}
	if called {
		t.Fatal("empty code must not hit the network")
	}
}
