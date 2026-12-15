package agent

import (
	"context"
	"errors"
	"net/url"
	"time"

	"robot/apps/local-agent-season/internal/business"
	"robot/apps/local-agent-season/internal/netdebug"
	"robot/apps/local-agent-season/internal/userkey"
)

func (s *Service) startAccountRestrictionCheckLocked(parent context.Context, id int64, r *businessRun, cfg business.Config, session business.Session) {
	if r.restrictionCancel != nil {
		r.restrictionCancel()
	}
	check, cancel := context.WithCancel(parent)
	r.restrictionCancel = cancel
	client, runtime, binding := s.businessClient, s.protocols, r.binding
	s.businessWG.Add(1)
	go func() {
		defer s.businessWG.Done()
		defer cancel()
		ctx, stop := context.WithTimeout(check, 25*time.Second)
		defer stop()
		ctx = netdebug.WithBodies(s.taskNetworkContext(ctx, id))
		status, err := client.CheckAccountRestriction(ctx, cfg, session, func(ctx context.Context) (userkey.Material, error) {
			ctx, stop := context.WithTimeout(ctx, 15*time.Second)
			defer stop()
			return runtime.UserEncryptionKey(ctx, id, binding, business.AppID)
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		if check.Err() != nil || s.businessRuns[id] != r || s.requireTaskSession() != nil {
			return
		}
		current, ok := runtime.Bindings()[id]
		if !ok || !sameBinding(current, binding) || current.Paused || current.Protocol != s.state.AuthProtocol {
			return
		}
		if saveErr := s.tasks.SaveAccountRestriction(id, binding.Protocol+":"+binding.Account.Ref, status); saveErr != nil {
			_ = s.tasks.AppendLog(id, "error", "拉黑检查结果保存失败")
		}
		if err != nil {
			// The transport error's URL may contain the member ID in its query.
			var transportErr *url.Error
			if errors.As(err, &transportErr) {
				err = transportErr.Err
			}
			_ = s.tasks.AppendLog(id, "warning", "拉黑状态未确认："+err.Error())
		} else if status == business.RestrictionBlocked {
			_ = s.tasks.AppendLog(id, "error", "该账号已被俱乐部拉黑")
		}
	}()
}
