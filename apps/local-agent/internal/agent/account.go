package agent

import (
	"context"
	"errors"
	"net/url"
	"robot/apps/local-agent/internal/business"
	"robot/apps/local-agent/internal/netdebug"
	"robot/apps/local-agent/internal/userkey"
	"time"
)

func (s *Service) startAccountRestrictionCheckLocked(id int64, r *businessRun, cfg business.Config, session business.Session) {
	if r.restrictionCancel != nil {
		r.restrictionCancel()
	}
	check, cancel := context.WithCancel(r.ctx)
	r.restrictionCancel = cancel
	cache := r.keys
	manager := s.protocols
	client := s.businessClient
	s.businessWG.Add(1)
	go func() {
		defer s.businessWG.Done()
		defer cancel()
		ctx, stop := context.WithTimeout(check, 25*time.Second)
		defer stop()
		ctx = netdebug.WithBodies(s.taskNetworkContext(ctx, id))
		status, err := client.CheckAccountRestriction(ctx, cfg, session, func(ctx context.Context) (userkey.Material, error) {
			return cache.Get(ctx, func(ctx context.Context) (userkey.Material, error) {
				ctx, stop := context.WithTimeout(ctx, 15*time.Second)
				defer stop()
				return manager.UserEncryptionKey(ctx, id, r.binding, business.AppID)
			})
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		if check.Err() != nil || !s.currentBusinessLocked(id, r) || r.session != session {
			return
		}
		if saveErr := s.tasks.SaveAccountRestriction(id, r.binding.Protocol+":"+r.binding.Account.Ref, status); saveErr != nil {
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
