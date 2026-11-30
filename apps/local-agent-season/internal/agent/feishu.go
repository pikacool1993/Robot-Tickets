package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"robot/apps/cloud-server/pkg/feishu"
	"robot/apps/local-agent-season/internal/cloud"
	"robot/apps/local-agent-season/internal/feishunotify"
	"robot/apps/local-agent-season/internal/protocols"
	"robot/apps/local-agent-season/internal/tasks"
)

type authNoticeState struct {
	Binding  string
	Online   bool
	Sequence uint64
}

func (s *Service) initFeishuLocked() {
	s.feishu = feishunotify.New(s.ctx)
	s.authNotice = map[int64]authNoticeState{}
	// The local store already encrypts values at rest. Only configuration is
	// cached; delivery events and retry state never survive process/session exit.
	if s.store != nil {
		raw, _ := s.store.Get(s.feishuCacheKeyLocked())
		var c feishu.Config
		if len(raw) > 0 && json.Unmarshal(raw, &c) == nil {
			_ = s.feishu.Configure(c)
		}
	}
}
func (s *Service) feishuCacheKeyLocked() string {
	sum := sha256.Sum256([]byte(s.config.ServerURL + "\x00" + s.session.Agent.ID))
	return "feishu-config.v1." + hex.EncodeToString(sum[:])
}
func (s *Service) syncFeishu(ctx context.Context, session *cloud.Session) {
	s.mu.Lock()
	if s.session != session || s.feishu == nil {
		s.mu.Unlock()
		return
	}
	client, manager := s.client, s.feishu
	s.mu.Unlock()
	var c feishu.Config
	err := client.Call(ctx, "GET", "/feishu-config", session.Token, nil, &c)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != session || s.feishu != manager {
		return
	}
	if err != nil {
		manager.SyncFailed()
		return
	}
	if manager.Configure(c) != nil {
		manager.SyncFailed()
		return
	}
	raw, _ := json.Marshal(c)
	if s.store != nil {
		_ = s.store.Put(s.feishuCacheKeyLocked(), raw)
	}
}

func (s *Service) GetFeishuStatus() (feishunotify.View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return feishunotify.View{}, err
	}
	if s.feishu == nil {
		return feishunotify.View{}, errors.New("飞书通知尚未初始化")
	}
	return s.feishu.View(), nil
}
func (s *Service) TestFeishu() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	if s.feishu == nil {
		return errors.New("飞书通知尚未初始化")
	}
	view := s.feishu.View()
	if !view.Enabled {
		return errors.New("飞书通知已关闭，请在服务端开启")
	}
	if !view.Configured {
		return errors.New("机器人未配置，请在服务端配置")
	}
	if !s.feishu.Enqueue(feishunotify.Event{ID: fmt.Sprintf("test:%d", time.Now().UnixNano()), Kind: "test", Text: fmt.Sprintf("【飞书测试】\n客户端：%s\n机器人连接测试", s.state.ClientNumber)}) {
		return errors.New("测试消息未能加入发送队列")
	}
	return nil
}

func selectedNames(t tasks.Task) string {
	names := strings.Join(t.ViewerNames, " ")
	if names == "" {
		return "未选择"
	}
	return names
}
func (s *Service) authNoticeLocked(t tasks.Task, b protocols.Binding) {
	if s.feishu == nil || b.Protocol != s.state.AuthProtocol {
		return
	}
	key := b.Protocol + ":" + b.Account.Ref + ":" + b.Generation
	previous := s.authNotice[t.ID]
	if previous.Binding != key {
		previous = authNoticeState{Binding: key}
	}
	if b.Status == "alive" {
		previous.Online = true
	}
	if b.Status == "expired" && previous.Online && s.feishu.View().AuthExpired {
		previous.Online = false
		previous.Sequence++
		s.feishu.Enqueue(feishunotify.Event{ID: fmt.Sprintf("auth:%d:%s:%d", t.ID, key, previous.Sequence), Kind: "auth_expired", Text: fmt.Sprintf("【授权失效】\n客户端：%s\n任务：#%d\n微信账号：%s\n观演人：%s\n原因：微信授权已失效，请重新授权", s.state.ClientNumber, t.ID, b.Account.Nickname, selectedNames(t))})
	}
	s.authNotice[t.ID] = previous
}

func (s *Service) syncFeishuForSession(session *cloud.Session) {
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	s.syncFeishu(ctx, session)
}
