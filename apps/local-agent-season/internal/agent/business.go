package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"robot/apps/local-agent-season/internal/business"
	"robot/apps/local-agent-season/internal/protocols"
	"robot/apps/local-agent-season/internal/userkey"
)

type businessAPI interface {
	Close()
	SeasonStock(context.Context, business.Config, business.Session) ([]business.SeasonTierStock, error)
	SeasonInfo(context.Context, business.Config, business.Session) (business.SeasonInfo, error)
	SeasonMembers(context.Context, business.Config, business.Session, int64) ([]business.SeasonMember, error)
	CreateSeasonOrder(context.Context, business.Config, business.Session, int64, []business.SeasonMember, business.SeasonOrderAddress, time.Time) (business.SeasonOrderResult, error)
	RefreshWithLogin(context.Context, business.Config, string, business.Session, func(context.Context) (string, error), func(string, string), func(business.Session)) (business.Session, []business.Person, error)
	CheckAccountRestriction(context.Context, business.Config, business.Session, func(context.Context) (userkey.Material, error)) (business.AccountRestriction, error)
}

type businessRun struct {
	binding     protocols.Binding
	cancel      context.CancelFunc
	session     business.Session
	busy        bool
	lastSuccess time.Time
	retryAt     time.Time
	failures    int
	automatic   bool
	autoRetry   bool

	restrictionCancel context.CancelFunc
}

func sameBinding(a, b protocols.Binding) bool {
	return a.Protocol == b.Protocol && a.Account.Ref == b.Account.Ref && a.Generation == b.Generation
}
func (s *Service) stopTaskBusinessLocked(id int64) {
	if r := s.businessRuns[id]; r != nil {
		r.cancel()
		delete(s.businessRuns, id)
	}
}
func (s *Service) cancelBusinessLocked() {
	for id := range s.businessRuns {
		s.stopTaskBusinessLocked(id)
	}
}
func (s *Service) businessLoop() {
	defer close(s.businessDone)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			s.reconcileBusinessLocked()
			if s.requireTaskSession() == nil {
				s.advanceSeasonLocked(time.Now())
				s.tickAutoRefreshLocked(time.Now())
			}
			s.mu.Unlock()
		}
	}
}
func (s *Service) reconcileBusinessLocked() {
	if s.requireTaskSession() != nil || s.protocols == nil {
		return
	}
	bindings := s.protocols.Bindings()
	for _, task := range s.tasks.Snapshot().Tasks {
		binding, ok := bindings[task.ID]
		if ok {
			s.authNoticeLocked(task, binding)
		}
		if r := s.businessRuns[task.ID]; r != nil && (!ok || !sameBinding(r.binding, binding) || binding.Status != "alive" || binding.Paused) {
			s.stopTaskBusinessLocked(task.ID)
		}
		if ok && binding.Status == "alive" && !binding.Paused && binding.Protocol == s.state.AuthProtocol && s.businessRuns[task.ID] == nil {
			_ = s.startReferenceLocked(task.ID, binding, false)
		}
	}
}

func (s *Service) RefreshReferencePeople(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	if s.seasonSubmitting[id] {
		return errors.New("套票订单正在提交，请稍候")
	}
	if s.protocols == nil {
		return errors.New("协议服务未初始化")
	}
	b, ok := s.protocols.Bindings()[id]
	if !ok || b.Status != "alive" || b.Protocol != s.state.AuthProtocol {
		return errors.New("请先完成微信账号授权")
	}
	if run := s.businessRuns[id]; run != nil && run.busy {
		return errors.New("正在获取参考名单")
	}
	if b.Paused {
		if err := s.protocols.ResumeTask(id); err != nil {
			return err
		}
		s.stopTaskBusinessLocked(id)
		b = s.protocols.Bindings()[id]
	}
	s.pauseSeasonForMaintenanceLocked(id, "")
	err := s.startReferenceLocked(id, b, false)
	if err != nil && s.saleRuns[id].Status == "maintenance" {
		s.finishSeasonStockLocked(id, seasonRun{Status: "maintenance_failed"}, "任务刷新失败，请重试")
	}
	return err
}

func (s *Service) startReferenceLocked(id int64, b protocols.Binding, automatic bool) error {
	data, err := s.tasks.Business(id)
	if err != nil {
		return err
	}
	account := b.Protocol + ":" + b.Account.Ref
	cfg := s.session.BusinessConfig
	var schedule businessRun
	if r := s.businessRuns[id]; r != nil && sameBinding(r.binding, b) {
		schedule = *r
	}
	if data.Account != account {
		data.People = nil
		data.AccountRestriction = ""
	}
	data.Account = account
	s.stopTaskBusinessLocked(id)
	ctx, cancel := context.WithCancel(s.ctx)
	r := &businessRun{binding: b, cancel: cancel, lastSuccess: schedule.lastSuccess, failures: schedule.failures, retryAt: schedule.retryAt, automatic: automatic}
	s.businessRuns[id] = r
	if err = cfg.Validate(); err != nil {
		data.Status, data.Message = "failed", err.Error()
		_ = s.tasks.SaveBusiness(id, data)
		return err
	}
	device, err := s.tasks.EnsureBusinessDeviceID(id, cfg.DeviceType)
	if err != nil {
		data.Status, data.Message = "failed", err.Error()
		_ = s.tasks.SaveBusiness(id, data)
		return err
	}
	data.DeviceID, data.DeviceType = device, cfg.DeviceType
	data.Status, data.Message = "loading", "正在重新登录并获取参考名单"
	if err := s.tasks.SaveBusiness(id, data); err != nil {
		return err
	}
	r.busy = true
	s.businessWG.Add(1)
	runtime := s.protocols
	go func() {
		defer s.businessWG.Done()
		request, done := context.WithTimeout(ctx, 2*time.Minute)
		defer done()
		session, people, err := s.businessClient.RefreshWithLogin(s.taskNetworkContext(request, id), cfg, device, business.Session{}, func(ctx context.Context) (string, error) {
			return runtime.MiniProgramCode(ctx, id, b, business.AppID)
		}, func(string, string) {}, func(session business.Session) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.businessRuns[id] == r && ctx.Err() == nil && s.requireTaskSession() == nil {
				s.startAccountRestrictionCheckLocked(ctx, id, r, cfg, session)
			}
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.businessRuns[id] != r || ctx.Err() != nil || s.requireTaskSession() != nil {
			return
		}
		current, ok := runtime.Bindings()[id]
		r.busy = false
		wasAutomatic := r.automatic
		r.automatic = false
		if !ok || !sameBinding(current, b) || current.Status != "alive" || current.Paused {
			return
		}
		r.session = session
		if business.IsTokenExpired(err) {
			r.session = business.Session{}
		}
		if r.session.Token == "" && r.restrictionCancel != nil {
			r.restrictionCancel()
		}
		// The account check may have saved a result while the reference list loaded.
		data, readErr := s.tasks.Business(id)
		if readErr != nil {
			return
		}
		changed := !sameViewerList(data.People, people)
		hadFailures := r.failures != 0
		if err != nil {
			r.failures++
			r.retryAt = time.Now().Add(syncRetryDelay(r.failures))
			r.autoRetry = wasAutomatic
			data.Status, data.Message = "failed", "参考名单获取失败，可手动刷新"
		} else {
			r.lastSuccess = time.Now()
			r.failures = 0
			r.retryAt = time.Time{}
			data.People = people
			data.Status, data.Message = "ready", fmt.Sprintf("已获取 %d 位参考观演人", len(people))
		}
		if s.tasks.SaveBusiness(id, data) == nil {
			if err == nil && s.saleRuns[id].Status == "session_expired" {
				s.saleRuns[id] = seasonRun{Status: "stopped"}
			}
			if err != nil {
				_ = s.tasks.AppendRetryLog(id, data.Message)
			} else if !wasAutomatic || changed || hadFailures {
				_ = s.tasks.AppendLog(id, "success", data.Message)
			}
		}
	}()
	return nil
}

func sameViewerList(a, b []business.Person) bool {
	return slices.EqualFunc(a, b, func(a, b business.Person) bool {
		a.Timestamp, b.Timestamp = 0, 0
		a.Signature, b.Signature = "", ""
		return a == b
	})
}
