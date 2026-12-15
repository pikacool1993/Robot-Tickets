package agent

import (
	"context"
	"errors"
	"robot/packages/proxyconfig"
	"time"
)

func (s *Service) proxyManager() (proxyconfig.Manager, context.Context, context.CancelFunc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return proxyconfig.Manager{}, nil, nil, err
	}
	if s.state.AuthProtocol != "yyb" {
		return proxyconfig.Manager{}, nil, nil, errors.New("协议代理目前仅支持 YYB")
	}
	provider, ok := s.protocols.(interface {
		ProxyConfiguration(context.Context) (proxyconfig.Manager, error)
	})
	if !ok {
		return proxyconfig.Manager{}, nil, nil, errors.New("协议服务未初始化")
	}
	ctx, cancel := context.WithTimeout(s.ctx, 45*time.Second)
	m, err := provider.ProxyConfiguration(ctx)
	if err != nil {
		cancel()
		return m, nil, nil, err
	}
	return m, ctx, cancel, nil
}
func (s *Service) ProxyProfiles() ([]proxyconfig.Profile, error) {
	m, ctx, cancel, e := s.proxyManager()
	if e != nil {
		return nil, e
	}
	defer cancel()
	return m.List(ctx)
}
func (s *Service) SaveProxyProfile(v proxyconfig.Input) error {
	m, ctx, cancel, e := s.proxyManager()
	if e != nil {
		return e
	}
	defer cancel()
	return s.proxyOutcome("保存配置", m.Save(ctx, v))
}
func (s *Service) DeleteProxyProfile(id int64) error {
	m, ctx, cancel, e := s.proxyManager()
	if e != nil {
		return e
	}
	defer cancel()
	return s.proxyOutcome("删除配置", m.Delete(ctx, id))
}
func (s *Service) TestProxyProfile(id int64, province, city string) (proxyconfig.TestResult, error) {
	m, ctx, cancel, e := s.proxyManager()
	if e != nil {
		return proxyconfig.TestResult{}, e
	}
	defer cancel()
	result, err := m.Test(ctx, id, province, city)
	return result, s.proxyOutcome("检测代理出口", err)
}
func (s *Service) ProxyAccounts() ([]proxyconfig.Account, error) {
	m, ctx, cancel, e := s.proxyManager()
	if e != nil {
		return nil, e
	}
	defer cancel()
	return m.Accounts(ctx)
}
func (s *Service) AccountProxy(ref string) (proxyconfig.Setting, error) {
	m, ctx, cancel, e := s.proxyManager()
	if e != nil {
		return proxyconfig.Setting{}, e
	}
	defer cancel()
	return m.Setting(ctx, ref)
}
func (s *Service) SaveAccountProxy(v proxyconfig.Setting) error {
	m, ctx, cancel, e := s.proxyManager()
	if e != nil {
		return e
	}
	defer cancel()
	return s.proxyOutcome("保存账号连接设置", m.SaveSetting(ctx, v))
}
func (s *Service) YYBBackendURL() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.requireTaskSession(); e != nil {
		return "", e
	}
	provider, ok := s.protocols.(interface {
		YYBBackendURL(context.Context) (string, error)
	})
	if !ok || s.state.AuthProtocol != "yyb" {
		return "", errors.New("请登录 YYB 并启动协议服务")
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	return provider.YYBBackendURL(ctx)
}

// Only operation names and outcomes enter runtime logs, never profile values or upstream diagnostics.
func (s *Service) proxyOutcome(operation string, err error) error {
	if s.log != nil {
		if err != nil {
			s.log.Warn("[代理] " + operation + "失败")
		} else {
			s.log.Info("[代理] " + operation + "成功")
		}
	}
	return err
}
