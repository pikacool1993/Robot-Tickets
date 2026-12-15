package main

import (
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"robot/apps/local-agent-season/internal/protocols"
	"robot/packages/proxyconfig"
)

func (a *App) GetProxyProfiles() ([]proxyconfig.Profile, error) { return a.service.ProxyProfiles() }
func (a *App) SaveProxyProfile(v proxyconfig.Input) error       { return a.service.SaveProxyProfile(v) }
func (a *App) DeleteProxyProfile(id int64) error                { return a.service.DeleteProxyProfile(id) }
func (a *App) TestProxyProfile(id int64, province, city string) (proxyconfig.TestResult, error) {
	return a.service.TestProxyProfile(id, province, city)
}
func (a *App) GetProxyAccounts() ([]proxyconfig.Account, error) { return a.service.ProxyAccounts() }
func (a *App) GetAccountProxy(ref string) (proxyconfig.Setting, error) {
	return a.service.AccountProxy(ref)
}
func (a *App) SaveAccountProxy(v proxyconfig.Setting) error { return a.service.SaveAccountProxy(v) }
func (a *App) OpenYYBBackend() error {
	u, e := a.service.YYBBackendURL()
	if e != nil {
		return e
	}
	wruntime.BrowserOpenURL(a.ctx, u)
	return nil
}

func (a *App) BeginAuthorizationWithProxy(id int64, v proxyconfig.ScanOptions) (protocols.Attempt, error) {
	return a.service.BeginAuthorizationWithProxy(id, v)
}
