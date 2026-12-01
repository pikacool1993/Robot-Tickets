package agent

import (
	"encoding/json"
	"errors"
	"time"
)

type AutoRefreshSettings struct {
	Enabled         bool `json:"enabled"`
	IntervalMinutes int  `json:"intervalMinutes"`
}

type SeasonOrderDelay struct {
	OrderMinMS int64 `json:"orderMinMS"`
	OrderMaxMS int64 `json:"orderMaxMS"`
}

func (v SeasonOrderDelay) validate() error {
	if v.OrderMinMS < 0 || v.OrderMaxMS < v.OrderMinMS || v.OrderMaxMS > 86400000 {
		return errors.New("首次下单偏移范围无效，须在 0～86400 秒内且最晚不小于最早")
	}
	return nil
}

func (s *Service) initSeasonOrderDelay() error {
	s.orderDelay = SeasonOrderDelay{OrderMinMS: 4500, OrderMaxMS: 7500}
	raw, err := s.store.Get("season-order-delay.v1")
	if err != nil {
		return err
	}
	if len(raw) > 0 && (json.Unmarshal(raw, &s.orderDelay) != nil || s.orderDelay.validate() != nil) {
		return errors.New("首次下单偏移设置无效")
	}
	return nil
}

func (s *Service) SaveSeasonOrderDelay(v SeasonOrderDelay) error {
	if err := v.validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	raw, _ := json.Marshal(v)
	if err := s.store.Put("season-order-delay.v1", raw); err != nil {
		return errors.New("首次下单偏移保存失败")
	}
	s.orderDelay = v
	return nil
}

func (v AutoRefreshSettings) validate() error {
	if v.IntervalMinutes < 1 || v.IntervalMinutes > 1440 {
		return errors.New("自动刷新间隔须为 1～1440 分钟的整数")
	}
	return nil
}

func (s *Service) initAutoRefresh() error {
	s.autoRefresh = AutoRefreshSettings{IntervalMinutes: 30}
	raw, err := s.store.Get("auto-refresh-settings.v1")
	if err != nil {
		return err
	}
	if len(raw) > 0 && (json.Unmarshal(raw, &s.autoRefresh) != nil || s.autoRefresh.validate() != nil) {
		return errors.New("自动刷新设置无效")
	}
	return nil
}
func (s *Service) SaveAutoRefreshSettings(v AutoRefreshSettings) error {
	if err := v.validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	raw, _ := json.Marshal(v)
	if err := s.store.Put("auto-refresh-settings.v1", raw); err != nil {
		return err
	}
	s.autoRefresh = v
	if !v.Enabled {
		for _, run := range s.businessRuns {
			if !run.automatic {
				run.retryAt = time.Time{}
				run.failures = 0
			}
		}
	}
	return nil
}
func (s *Service) tickAutoRefreshLocked(now time.Time) {
	if !s.autoRefresh.Enabled || s.protocols == nil || now.Before(s.nextAutoRefresh) {
		return
	}
	for _, run := range s.businessRuns {
		if run.automatic {
			return
		}
	}
	var chosen int64
	var dueAt time.Time
	bindings := s.protocols.Bindings()
	sale := s.seasonSaleAtLocked(now)
	for id, run := range s.businessRuns {
		b, ok := bindings[id]
		if !ok || b.Paused || b.Status != "alive" || b.Protocol != s.state.AuthProtocol || !sameBinding(b, run.binding) || run.busy {
			continue
		}
		switch s.saleRuns[id].Status {
		case "maintenance", "checking_stock", "sale_ready", "checking_members", "waiting_order", "submitting_order", "stopping_order":
			continue
		case "maintenance_failed":
			if !run.autoRetry {
				continue
			}
		case "waiting":
			if sale.Status != "waiting" || !sale.Now.Before(sale.SaleAt.Add(-30*time.Second)) {
				continue
			}
		}
		attempt := s.protocols.Attempt(id)
		switch attempt.Status {
		case "", "none", "confirmed", "expired", "failed", "cancelled", "timeout":
		default:
			continue
		}
		due := run.retryAt
		if due.IsZero() && !run.lastSuccess.IsZero() {
			due = run.lastSuccess.Add(time.Duration(s.autoRefresh.IntervalMinutes) * time.Minute)
		}
		if due.IsZero() || now.Before(due) {
			continue
		}
		if chosen == 0 || due.Before(dueAt) || (due.Equal(dueAt) && id < chosen) {
			chosen, dueAt = id, due
		}
	}
	if chosen == 0 {
		return
	}
	s.nextAutoRefresh = now.Add(2 * time.Second)
	s.pauseSeasonForMaintenanceLocked(chosen, "")
	if err := s.startReferenceLocked(chosen, bindings[chosen], true); err != nil {
		if run := s.businessRuns[chosen]; run != nil {
			run.automatic = false
			run.autoRetry = true
			run.failures++
			run.retryAt = now.Add(syncRetryDelay(run.failures))
		}
		if s.saleRuns[chosen].Status == "maintenance" {
			s.finishSeasonStockLocked(chosen, seasonRun{Status: "maintenance_failed"}, "自动刷新失败，请手动刷新")
		}
	}
}
