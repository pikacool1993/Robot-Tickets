package protocols

import (
	"context"
	"errors"
	"robot/packages/proxyconfig"
)

func (m *Manager) ProxyConfiguration(ctx context.Context) (proxyconfig.Manager, error) {
	m.mu.Lock()
	ready := m.active == "yyb" && m.state["yyb"] == "running"
	m.mu.Unlock()
	if !ready || !m.identity(ctx, "yyb") {
		return proxyconfig.Manager{}, errors.New("请登录 YYB 并启动协议服务")
	}
	client := m.client("yyb")
	return proxyconfig.Manager{Call: func(ctx context.Context, method, path string, body, out any) error {
		err := client.call(ctx, method, path, body, out)
		var ce *callError
		if errors.As(err, &ce) {
			switch ce.status {
			case 409:
				return errors.New("配置仍被账号使用或与现有名称冲突，请刷新并检查关联账号")
			case 404:
				return errors.New("账号或配置已在后台删除，请刷新列表")
			case 400:
				return errors.New("配置未通过 Enhanced 校验，请检查代理地址、业务编号、密钥和地区设置")
			case 403:
				return errors.New("协议管理接口未获得管理员权限")
			case 502:
				return errors.New("代理提取或连接失败，请检查套餐、授权方式、白名单和网络")
			}
		}
		return err
	}}, nil
}
func (m *Manager) YYBBackendURL(ctx context.Context) (string, error) {
	if _, err := m.ProxyConfiguration(ctx); err != nil {
		return "", err
	}
	return m.client("yyb").base + "/", nil
}
