package protocols

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

type yybAdapter struct {
	*adapter
	scanOptions any
	confirming  string
	retries     int
}

var _ Protocol = (*yybAdapter)(nil)
var _ HealthChecker = (*yybAdapter)(nil)
var _ AccountSynchronizer = (*yybAdapter)(nil)
var _ AvatarURLProvider = (*yybAdapter)(nil)

func (a *yybAdapter) CheckHealth(ctx context.Context) error {
	var d struct {
		OK bool `json:"ok"`
	}
	if err := a.call(ctx, "GET", "/health", nil, &d); err != nil {
		return err
	}
	if !d.OK {
		return errors.New("YYB 协议健康检查未通过")
	}
	return nil
}

func (a *yybAdapter) SyncAccount(ctx context.Context, acc Account) (json.RawMessage, error) {
	var data json.RawMessage
	err := a.call(ctx, "POST", "/accounts/resync", map[string]string{"ref": acc.Ref}, &data)
	return data, err
}

func (a *yybAdapter) AvatarURL(acc Account) string {
	mac := hmac.New(sha256.New, []byte(a.token))
	mac.Write([]byte("avatar:" + acc.Ref))
	return a.base + "/robot/avatar?ref=" + url.QueryEscape(acc.Ref) + "&signature=" + hex.EncodeToString(mac.Sum(nil))
}

func (a *yybAdapter) Begin(ctx context.Context) (Scan, error) {
	var d struct {
		ID    string `json:"session_id"`
		Image string `json:"image_base64"`
	}
	err := a.call(ctx, "POST", "/qr?as_base64=true", a.scanOptions, &d)
	return Scan{ID: d.ID, Image: d.Image, Status: "pending"}, err
}

func (a *yybAdapter) Poll(ctx context.Context, id string) (Scan, error) {
	s := Scan{ID: id, Status: "pending"}
	var d struct{ Status string }
	var err error
	if a.confirming == id && id != "" {
		d.Status = "authorized"
	} else {
		err = a.call(ctx, "GET", "/qr/"+url.PathEscape(id)+"/poll", nil, &d)
	}
	if err != nil {
		var ce *callError
		if errors.As(err, &ce) && ce.status == 404 {
			s.Status = "expired"
			return s, nil
		}
		if ce != nil && (ce.noRetry || ce.status >= 400 && ce.status < 500 && ce.status != 429) {
			return failedYYBScan(s, "查询扫码状态", err)
		}
		return s, err
	}
	s.Status = d.Status
	if s.Status == "unknown" {
		s.Status = "failed"
	}
	if d.Status == "authorized" || d.Status == "confirmed" {
		var acc struct {
			OpenID   string `json:"openid"`
			Nickname string `json:"nickname"`
		}
		err = a.call(ctx, "POST", "/qr/"+url.PathEscape(id)+"/confirm", struct{}{}, &acc)
		if err != nil {
			var ce *callError
			if errors.As(err, &ce) && !ce.noRetry && (ce.status == 409 || ce.status == 502) && a.retries < 11 {
				a.confirming = id
				a.retries++
				s.Status = "authorized"
				return s, err
			}
			return failedYYBScan(s, "保存账号", err)
		}
		if acc.OpenID == "" {
			return failedYYBScan(s, "保存账号", errors.New("确认响应缺少账号标识"))
		}
		s.Account = &Account{Ref: acc.OpenID, Nickname: acc.Nickname}
		s.Status = "confirmed"
	}
	return s, nil
}

func (a *yybAdapter) Maintain(ctx context.Context, acc Account) (string, error) {
	var d struct{ Status string }
	err := a.call(ctx, "GET", "/account?ref="+url.QueryEscape(acc.Ref), nil, &d)
	var ce *callError
	if errors.As(err, &ce) && ce.status == 404 {
		return "missing", nil
	}
	if err != nil {
		return "unknown", err
	}
	if d.Status == "alive" {
		return "alive", nil
	}
	if d.Status == "expired" {
		return "expired", nil
	}
	return "unknown", nil
}

func (a *yybAdapter) Logout(ctx context.Context, acc Account) error {
	err := a.call(ctx, "DELETE", "/accounts?ref="+url.QueryEscape(acc.Ref), nil, nil)
	var ce *callError
	if errors.As(err, &ce) && ce.status == 404 {
		return nil
	}
	return err
}

// Keep response bodies, callback URLs and account identifiers out of UI and logs.
func failedYYBScan(s Scan, stage string, err error) (Scan, error) {
	s.Status = "failed"
	var ce *callError
	if errors.As(err, &ce) && ce.callback && ce.status == 422 && ce.upstream == 403 {
		return s, errors.New("应用宝授权回调被上游拒绝（HTTP 403，YYB 422）。本次授权未完成，已停止重试。")
	}
	if errors.As(err, &ce) && ce.upstream >= 400 && ce.upstream <= 599 {
		return s, fmt.Errorf("YYB %s失败（HTTP %d，上游 HTTP %d），已停止重试", stage, ce.status, ce.upstream)
	}
	return s, fmt.Errorf("YYB %s失败，%w", stage, err)
}
