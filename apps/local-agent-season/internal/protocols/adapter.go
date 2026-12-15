package protocols

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"robot/apps/local-agent-season/internal/netdebug"
	"strings"
	"time"
)

type Account struct {
	Ref      string `json:"ref"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar,omitempty"`
}
type Scan struct {
	ID      string   `json:"-"`
	Image   string   `json:"image"`
	Status  string   `json:"status"`
	Avatar  string   `json:"-"`
	Account *Account `json:"-"`
}

// Protocol deliberately exposes only the capabilities required in the first release.
type Protocol interface {
	Begin(context.Context) (Scan, error)
	Poll(context.Context, string) (Scan, error)
	Maintain(context.Context, Account) (string, error)
	Logout(context.Context, Account) error
}

// Optional capabilities mirror protocol-specific client operations without
// forcing one protocol to emulate endpoints that it does not provide.
type HealthChecker interface {
	CheckHealth(context.Context) error
}
type AccountProfileReader interface {
	GetAccountProfile(context.Context, Account) (json.RawMessage, error)
}
type AccountSynchronizer interface {
	SyncAccount(context.Context, Account) (json.RawMessage, error)
}
type AutoHeartbeatController interface {
	SetAutoHeartbeat(context.Context, Account, bool) error
}
type AvatarURLProvider interface {
	AvatarURL(Account) string
}

type adapter struct {
	kind, base, token, proxy string
	client                   *http.Client
}
type envelope struct {
	Code    int             `json:"code"`
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
}
type callError struct {
	callback     bool
	status, code int
	noRetry      bool
	upstream     int
}
type networkError struct{}

func (*networkError) Error() string { return "协议服务暂时无法连接" }
func (*networkError) Timeout() bool { return true }

func (e *callError) Error() string {
	return fmt.Sprintf("协议请求未成功（HTTP %d，业务码 %d）", e.status, e.code)
}
func (a *adapter) call(ctx context.Context, method, path string, body any, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	requestPath := path
	if a.kind == "yyb" && path != "/health" {
		requestPath = "/robot" + path
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+requestPath, &buf)
	if err != nil {
		return errors.New("协议请求参数无效")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.token)
	started := time.Now()
	netdebug.Body(ctx, a.kind, method, requestPath, "请求体", 0, buf.Bytes())
	res, err := a.client.Do(req)
	if err != nil {
		netdebug.Response(ctx, a.kind, method, path, 0, nil, started, err)
		return &networkError{}
	}
	defer res.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
	netdebug.Response(ctx, a.kind, method, path, res.StatusCode, raw, started, readErr)
	netdebug.Body(ctx, a.kind, method, requestPath, "响应体", res.StatusCode, raw)
	if readErr != nil || len(raw) > 8<<20 {
		return errors.New("协议响应读取失败或过大")
	}
	var e envelope
	if json.Unmarshal(raw, &e) != nil {
		return errors.New("协议响应无法解析")
	}
	success := e.Code == 0
	if a.kind == "wechat" {
		success = e.Success
		if strings.Contains(path, "LoginGetQRCar") {
			success = e.Success && e.Code == 1
		}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || !success {
		var info struct {
			Stage     string `json:"stage"`
			Retryable *bool  `json:"retryable"`
			Upstream  int    `json:"upstream_http_status"`
		}
		_ = json.Unmarshal(e.Data, &info)
		return &callError{callback: info.Stage == "appstore_oauth_callback", status: res.StatusCode, code: e.Code, noRetry: info.Retryable != nil && !*info.Retryable, upstream: info.Upstream}
	}
	if out != nil {
		if err = json.Unmarshal(e.Data, out); err != nil {
			return errors.New("协议响应字段无效")
		}
	}
	return nil
}
func localClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("协议服务不允许重定向") }}
}

func adapt(a *adapter) Protocol {
	if a.kind == "yyb" {
		return &yybAdapter{adapter: a}
	}
	return &wechatAdapter{a}
}
