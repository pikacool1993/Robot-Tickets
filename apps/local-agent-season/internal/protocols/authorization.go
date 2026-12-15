package protocols

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"robot/packages/proxyconfig"
	"time"

	"robot/apps/local-agent-season/internal/netdebug"
)

func terminal(status string) bool {
	switch status {
	case "confirmed", "expired", "cancelled", "failed", "timeout":
		return true
	}
	return false
}
func (m *Manager) Bindings() map[int64]Binding {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int64]Binding{}
	for id, b := range m.doc.Bindings {
		out[id] = b
	}
	return out
}
func (m *Manager) Begin(taskID int64, k string) (Attempt, error) {
	return m.BeginWithProxy(taskID, k, proxyconfig.ScanOptions{})
}
func (m *Manager) BeginWithProxy(taskID int64, k string, options proxyconfig.ScanOptions) (Attempt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != k || m.workCtx == nil {
		return Attempt{}, errors.New("请先登录当前协议")
	}
	if m.state[k] != "running" {
		return Attempt{}, errors.New("请先启动协议服务")
	}
	if old := m.attempts[taskID]; old != nil && old.cancel != nil {
		if !terminal(old.Status) {
			m.taskLog(taskID, "info", "重新获取二维码，上一轮扫码已取消")
		}
		old.cancel()
	}
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return Attempt{}, e
	}
	ctx, cancel := context.WithTimeout(m.workCtx, 5*time.Minute)
	a := &Attempt{ID: hex.EncodeToString(b), TaskID: taskID, Protocol: k, Status: "creating", ExpiresAt: time.Now().Add(5 * time.Minute), cancel: cancel}
	m.attempts[taskID] = a
	m.taskLog(taskID, "info", "开始扫码授权")
	out := *a
	m.wg.Add(1)
	go m.authorize(ctx, a, options)
	return out, nil
}
func (m *Manager) Attempt(taskID int64) Attempt {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a := m.attempts[taskID]; a != nil {
		return *a
	}
	return Attempt{TaskID: taskID, Status: "none"}
}
func (m *Manager) updateAttempt(a *Attempt, status, message string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.attempts[a.TaskID] != a || terminal(a.Status) {
		return false
	}
	a.Status = status
	a.Message = message
	if terminal(status) {
		level := "warning"
		if status == "failed" {
			level = "error"
		}
		if status == "failed" && a.Protocol == "yyb" && message != "" {
			m.taskLog(a.TaskID, level, message)
		} else {
			m.taskLog(a.TaskID, level, map[string]string{"expired": "二维码已过期", "cancelled": "扫码已取消", "failed": "扫码授权失败，请重试", "timeout": "扫码授权超时"}[status])
		}
		a.Image = ""
	}
	return true
}
func (m *Manager) authorize(ctx context.Context, a *Attempt, options proxyconfig.ScanOptions) {
	defer m.wg.Done()
	defer a.cancel()
	ctx = netdebug.WithTask(ctx, a.TaskID, func(message string) {
		m.taskLog(a.TaskID, "debug", message)
	})
	// Every task owns an interface and an explicit account reference; adapters hold no current-account state.
	var protocol Protocol = adapt(m.client(a.Protocol))
	if yyb, ok := protocol.(*yybAdapter); ok {
		yyb.scanOptions = options
	}
	s, e := protocol.Begin(ctx)
	if e != nil {
		status := "failed"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			status = "timeout"
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			status = "cancelled"
		}
		m.updateAttempt(a, status, e.Error())
		return
	}
	if s.ID == "" || s.Image == "" {
		m.updateAttempt(a, "failed", "协议未返回二维码")
		return
	}
	m.mu.Lock()
	if m.attempts[a.TaskID] != a || ctx.Err() != nil {
		m.mu.Unlock()
		return
	}
	a.scanID = s.ID
	a.Image = s.Image
	a.Status = "pending"
	m.mu.Unlock()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var scanAvatar string // Scoped to this attempt; never reuse a previous account's avatar.
	for {
		select {
		case <-ctx.Done():
			status := "cancelled"
			msg := "扫码已取消"
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				status = "timeout"
				msg = "扫码超过 5 分钟，请重新获取"
			}
			m.updateAttempt(a, status, msg)
			return
		case <-tick.C:
		}
		s, e = protocol.Poll(ctx, s.ID)
		if e != nil {
			if ctx.Err() != nil {
				continue
			}
			if a.Protocol == "yyb" {
				if s.Status == "authorized" {
					m.updateAttempt(a, "authorized", "微信已确认，正在保存账号（"+e.Error()+"）")
					continue
				}
				if s.Status == "failed" {
					m.updateAttempt(a, "failed", e.Error())
					return
				}
				m.updateAttempt(a, "pending", "YYB 查询扫码状态失败，正在重试（"+e.Error()+"）")
			} else {
				m.updateAttempt(a, "pending", "暂时无法检查扫码状态，正在重试")
			}
			continue
		}
		if s.Avatar != "" {
			scanAvatar = s.Avatar
		}
		if s.Account != nil && s.Account.Ref != "" {
			if s.Account.Avatar == "" {
				s.Account.Avatar = scanAvatar
			}
			m.mu.Lock()
			if ctx.Err() != nil || m.attempts[a.TaskID] != a || terminal(a.Status) {
				m.mu.Unlock()
				return
			}
			old, exists := m.doc.Bindings[a.TaskID]
			m.doc.Bindings[a.TaskID] = Binding{Generation: a.ID, Protocol: a.Protocol, Account: *s.Account, Status: "alive"}
			if e = m.saveLocked(); e != nil {
				if exists {
					m.doc.Bindings[a.TaskID] = old
				} else {
					delete(m.doc.Bindings, a.TaskID)
				}
				a.Status = "failed"
				a.Message = "账号绑定保存失败，原绑定已保留"
				m.taskLog(a.TaskID, "error", a.Message)
			} else {
				m.taskLog(a.TaskID, "success", "扫码授权成功，协议账号已绑定")
				a.Status = "confirmed"
				a.Message = "协议账号已登录，正在准备业务登录"
			}
			a.Image = ""
			m.mu.Unlock()
			return
		}
		msg := ""
		if s.Status == "verification" {
			msg = "微信要求额外验证，请在微信端完成后继续等待；若无法完成请重新扫码"
		}
		if s.Status == "expired" {
			msg = "二维码已过期，请重新获取"
		}
		m.updateAttempt(a, s.Status, msg)
		if terminal(s.Status) {
			return
		}
	}
}
func (m *Manager) checkAccounts(ctx context.Context, k string) {
	bindings := m.Bindings()
	results := map[string]string{}
	var p Protocol = adapt(m.client(k))
	for id, b := range bindings {
		if b.Protocol != k {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if _, ok := results[b.Account.Ref]; ok {
			continue
		}
		lock := m.accountLock(k, b.Account.Ref)
		lock.Lock()
		taskCtx := netdebug.WithTask(ctx, id, func(message string) { m.taskLog(id, "debug", message) })
		state, e := p.Maintain(taskCtx, b.Account)
		lock.Unlock()
		if e != nil {
			state = "unknown"
		}
		results[b.Account.Ref] = state
	}
	if ctx.Err() != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, b := range m.doc.Bindings {
		if b.Protocol == k {
			if state, ok := results[b.Account.Ref]; ok {
				// Do not attach an old maintenance result to a newly rebound account.
				observed, existed := bindings[id]
				if !existed || observed.Protocol != b.Protocol || observed.Account.Ref != b.Account.Ref || observed.Generation != b.Generation {
					continue
				}
				label := "微信账号心跳"
				if k == "yyb" {
					label = "YYB 账号状态检查"
				}
				level, text := "warning", label+"异常：暂时无法确认账号状态，下轮重试"
				switch state {
				case "alive":
					level, text = "success", label+"成功：账号在线"
				case "missing":
					level, text = "error", "协议账号不存在，可能已在后台删除，请重新绑定"
				case "expired":
					level, text = "error", label+"失败：账号已失效，请重新扫码"
				}
				if state != b.Status {
					if state == "alive" {
						text = "账号状态已恢复：在线"
					}
					m.taskLog(id, level, text)
				}
				b.Status = state
				m.doc.Bindings[id] = b
			}
		}
	}
	if m.saveLocked() != nil {
		m.messages[k] = "账号检查结果保存失败"
	}
}
func (m *Manager) DeleteTask(ctx context.Context, id int64) error {
	m.mu.Lock()
	if a := m.attempts[id]; a != nil {
		if a.cancel != nil {
			a.cancel()
		}
		delete(m.attempts, id)
	}
	binding, exists := m.doc.Bindings[id]
	m.mu.Unlock()
	if exists {
		var p Protocol = adapt(m.client(binding.Protocol))
		lock := m.accountLock(binding.Protocol, binding.Account.Ref)
		lock.Lock()
		err := p.Logout(ctx, binding.Account)
		lock.Unlock()
		if err != nil {
			return errors.New("协议账号退出未确认，任务尚未删除，请启动所属协议后重试")
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.doc.Bindings, id)
	if e := m.saveLocked(); e != nil {
		if exists {
			m.doc.Bindings[id] = binding
		}
		return e
	}
	return nil
}
