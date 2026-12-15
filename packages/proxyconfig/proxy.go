// Package proxyconfig provides protocol-independent proxy management models.
// Backends own persistence and resolution. This package keeps no configuration copy.
package proxyconfig

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

type Call func(context.Context, string, string, any, any) error
type Manager struct{ Call Call }

type Profile struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Provider          string `json:"provider"`
	ProxyType         string `json:"proxy_type"`
	TradeNo           string `json:"trade_no"`
	AuthorizationMode string `json:"authorization_mode"`
	Address           string `json:"address"`
	Username          string `json:"username"`
	HasSecret         bool   `json:"has_secret"`
	Bound             int    `json:"bound"`
}
type Input struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Provider          string `json:"provider"`
	ProxyType         string `json:"proxy_type"`
	TradeNo           string `json:"trade_no"`
	APIKey            string `json:"api_key"`
	AuthorizationMode string `json:"authorization_mode"`
	Address           string `json:"address"`
	Username          string `json:"username"`
	Password          string `json:"password"`
}
type rawProfile struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Provider  string `json:"provider"`
	ProxyType string `json:"proxy_type"`
	APIURL    string `json:"api_url"`
}
type Account struct {
	ID       int64   `json:"id"`
	Ref      string  `json:"openid"`
	Nickname *string `json:"nickname"`
	Status   *string `json:"status"`
}
type Setting struct {
	Ref                string `json:"ref"`
	Mode               string `json:"mode"`
	ProfileID          *int64 `json:"provider_profile_id"`
	Province           string `json:"region_province"`
	City               string `json:"region_city"`
	RegionCode         string `json:"region_code"`
	ProtocolMode       string `json:"protocol_proxy_mode"`
	RefreshAhead       int64  `json:"refresh_ahead_minutes"`
	KeepaliveSupported bool   `json:"keepalive_supported"`
	KeepaliveNote      string `json:"keepalive_note"`
}
type ScanOptions struct {
	ProfileID *int64 `json:"provider_profile_id"`
	Mode      string `json:"mode,omitempty"`
	Province  string `json:"region_province"`
	City      string `json:"region_city"`
	ScanOnly  bool   `json:"scan_only"`
}
type TestResult struct {
	Resolved   bool   `json:"resolved"`
	Proxy      string `json:"proxy"`
	ExitIP     string `json:"exit_ip"`
	Country    string `json:"exit_country"`
	Region     string `json:"exit_region"`
	City       string `json:"exit_city"`
	ProbeError string `json:"probe_error"`
}

func (m Manager) raw(ctx context.Context) ([]rawProfile, error) {
	var v []rawProfile
	e := m.Call(ctx, "GET", "/api/proxy-profiles", nil, &v)
	return v, e
}
func (m Manager) Accounts(ctx context.Context) ([]Account, error) {
	var v []Account
	e := m.Call(ctx, "GET", "/accounts?include_members=true", nil, &v)
	return v, e
}
func (m Manager) Setting(ctx context.Context, ref string) (Setting, error) {
	var v Setting
	e := m.Call(ctx, "GET", "/accounts/proxy?ref="+url.QueryEscape(ref), nil, &v)
	v.Ref = ref
	return v, e
}
func (m Manager) List(ctx context.Context) ([]Profile, error) {
	raw, err := m.raw(ctx)
	if err != nil {
		return nil, err
	}
	accounts, err := m.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	counts := map[int64]int{}
	for _, a := range accounts {
		s, e := m.Setting(ctx, a.Ref)
		if e != nil {
			return nil, e
		}
		if s.ProfileID != nil {
			counts[*s.ProfileID]++
		}
	}
	out := make([]Profile, 0, len(raw))
	for _, v := range raw {
		p := Profile{ID: v.ID, Name: v.Name, Provider: v.Provider, ProxyType: v.ProxyType, Bound: counts[v.ID]}
		u, e := url.Parse(v.APIURL)
		if e == nil && u != nil {
			if v.Provider == "juliang" {
				p.TradeNo = u.Query().Get("trade_no")
				p.AuthorizationMode = u.Query().Get("mode")
				p.HasSecret = u.Query().Get("key") != ""
			} else if v.Provider == "static" {
				p.Address = u.Host
				if u.User != nil {
					p.Username = u.User.Username()
					_, p.HasSecret = u.User.Password()
				}
			}
		}
		out = append(out, p)
	}
	return out, nil
}
func (m Manager) Save(ctx context.Context, in Input) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 50 {
		return errors.New("配置名称应为 1 至 50 个字符")
	}
	if in.Provider != "static" && in.Provider != "juliang" {
		return errors.New("客户端仅支持巨量和自定义固定代理，请在后台管理其他供应商")
	}
	if in.ProxyType != "http" && in.ProxyType != "socks5" {
		return errors.New("代理类型必须为 HTTP 或 SOCKS5")
	}
	var existing rawProfile
	if in.ID > 0 {
		all, e := m.raw(ctx)
		if e != nil {
			return e
		}
		found := false
		for _, p := range all {
			if p.ID == in.ID {
				existing = p
				found = true
				break
			}
		}
		if !found {
			return errors.New("配置已不存在，请刷新列表")
		}
		if existing.Provider != in.Provider {
			return errors.New("编辑时不能切换供应商，请新建配置")
		}
	}
	u, _ := url.Parse(existing.APIURL)
	body := map[string]any{"name": in.Name, "provider": in.Provider, "proxy_type": in.ProxyType}
	if in.Provider == "juliang" {
		key := strings.TrimSpace(in.APIKey)
		if key == "" && u != nil {
			key = u.Query().Get("key")
		}
		if len(key) != 32 {
			return errors.New("巨量 API Key 必须为 32 位十六进制字符串")
		}
		for _, c := range key {
			if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
				return errors.New("巨量 API Key 格式错误")
			}
		}
		trade := strings.TrimSpace(in.TradeNo)
		if len(trade) < 8 || len(trade) > 32 {
			return errors.New("巨量业务编号必须为 8 至 32 位数字")
		}
		for _, c := range trade {
			if c < '0' || c > '9' {
				return errors.New("巨量业务编号必须为数字")
			}
		}
		if in.AuthorizationMode != "auth" && in.AuthorizationMode != "whitelist" {
			return errors.New("请选择巨量授权方式")
		}
		body["trade_no"] = trade
		body["api_key"] = key
		body["authorization_mode"] = in.AuthorizationMode
	} else {
		address := strings.TrimSpace(in.Address)
		parsed, e := url.Parse(in.ProxyType + "://" + address)
		if e != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return errors.New("代理地址请填写主机和端口，不含协议或认证信息")
		}
		port, e := strconv.Atoi(parsed.Port())
		if e != nil || port < 1 || port > 65535 {
			return errors.New("端口必须为 1 至 65535")
		}
		password := in.Password
		if password == "" && in.Username != "" && u != nil && u.User != nil {
			if u.Host != parsed.Host || in.Username != u.User.Username() {
				return errors.New("更换代理地址或用户名时请重新输入密码")
			}
			password, _ = u.User.Password()
		}
		if in.Username != "" {
			parsed.User = url.UserPassword(in.Username, password)
		} else if password != "" {
			return errors.New("使用代理密码时请填写用户名")
		}
		body["api_url"] = parsed.String()
	}
	method, path := "POST", "/api/proxy-profiles"
	if in.ID > 0 {
		method = "PUT"
		path += "/" + strconv.FormatInt(in.ID, 10)
	}
	return m.Call(ctx, method, path, body, nil)
}
func (m Manager) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("无效配置")
	}
	return m.Call(ctx, "DELETE", "/api/proxy-profiles/"+strconv.FormatInt(id, 10), nil, nil)
}
func (m Manager) SaveSetting(ctx context.Context, s Setting) error {
	if strings.TrimSpace(s.Ref) == "" {
		return errors.New("请选择账号")
	}
	if s.ProfileID == nil {
		s.Mode = "direct"
	}
	if s.RefreshAhead == 0 {
		s.RefreshAhead = 5
	}
	return m.Call(ctx, "PUT", "/accounts/proxy", s, nil)
}
func (m Manager) Test(ctx context.Context, id int64, province, city string) (TestResult, error) {
	var v TestResult
	if id <= 0 {
		return v, errors.New("请先保存并选择代理配置")
	}
	err := m.Call(ctx, "POST", "/accounts/proxy/test", map[string]any{"provider_profile_id": id, "region_province": province, "region_city": city}, &v)
	if err != nil {
		return v, err
	}
	if v.ProbeError != "" {
		return v, errors.New("已提取代理，但出口检测失败，请检查套餐有效期、认证及白名单")
	}
	if !v.Resolved || v.ExitIP == "" {
		return v, errors.New("未检测到可用代理出口")
	}
	return v, nil
}
