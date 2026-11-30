package agent

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"time"

	protocol "robot/apps/cloud-server/pkg/clientprotocol"
	"robot/apps/local-agent-season/internal/business"
	"robot/apps/local-agent-season/internal/ippool"
	"robot/apps/local-agent-season/internal/tasks"
)

type seasonRun struct {
	Status          string                    `json:"status"`
	Tier            *business.SeasonTierStock `json:"tier,omitempty"`
	cancel          context.CancelFunc
	request         context.Context
	authorizationID string
}
type SaleSnapshot struct {
	protocol.SeasonSale
	Now    time.Time `json:"now"`
	Status string    `json:"status"`
}
type SeasonView struct {
	AutoRefresh AutoRefreshSettings `json:"autoRefresh"`
	tasks.View
	Sale SaleSnapshot        `json:"sale"`
	Runs map[int64]seasonRun `json:"runs"`
}
type StartResult struct {
	Started []int64          `json:"started"`
	Skipped map[int64]string `json:"skipped"`
}

func (s *Service) resetSaleLocked() {
	s.sale = SaleSnapshot{}
	s.saleSynced = time.Time{}
	s.saleOffset = 0
	s.cancelSeasonRunsLocked()
}

func (s *Service) cancelSeasonRunsLocked() {
	for _, run := range s.saleRuns {
		if run.cancel != nil {
			run.cancel()
		}
	}
	clear(s.saleRuns)
}
func (s *Service) saleLoop() {
	defer close(s.saleDone)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			_ = s.RefreshSeasonSale()
		case <-s.saleWake:
			_ = s.RefreshSeasonSale()
		}
	}
}
func (s *Service) RefreshSeasonSale() error {
	s.saleFetchMu.Lock()
	defer s.saleFetchMu.Unlock()
	s.mu.Lock()
	if err := s.requireTaskSession(); err != nil {
		s.mu.Unlock()
		return err
	}
	client, session := s.client, s.session
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
	defer cancel()
	start := time.Now()
	var response protocol.SeasonSaleSnapshot
	err := client.Call(ctx, "GET", "/season-sale", session.Token, nil, &response)
	end := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != session || s.requireTaskSession() != nil {
		return errors.New("登录会话已变化")
	}
	if err != nil || response.UnixMillis <= 0 {
		s.saleSynced = time.Time{}
		return errors.New("无法同步云端套票开售配置")
	}
	s.sale.SeasonSale = response.SeasonSale
	s.saleSynced = end
	s.saleOffset = time.UnixMilli(response.UnixMillis).Sub(start.Add(end.Sub(start) / 2))
	s.advanceSeasonLocked(end)
	return nil
}
func (s *Service) seasonSaleAtLocked(now time.Time) SaleSnapshot {
	v := s.sale
	v.Now = now.Add(s.saleOffset)
	switch {
	case s.saleSynced.IsZero() || now.Sub(s.saleSynced) > 15*time.Second:
		v.Status = "unsynced"
	case v.SaleAt.IsZero() || v.Name == "":
		v.Status = "unconfigured"
	case !v.Enabled:
		v.Status = "disabled"
	case !v.Now.Before(v.SaleAt):
		v.Status = "open"
	default:
		v.Status = "waiting"
	}
	return v
}
func (s *Service) advanceSeasonLocked(now time.Time) {
	sale := s.seasonSaleAtLocked(now)
	for id, r := range s.saleRuns {
		if r.Status == "maintenance" {
			s.advanceSeasonMaintenanceLocked(id, r, sale.Status)
			continue
		}
		if r.Status != "waiting" && r.Status != "checking_stock" && r.Status != "sale_ready" {
			continue
		}
		switch sale.Status {
		case "open":
			if r.Status == "waiting" {
				s.startSeasonStockLocked(id)
			}
		case "waiting":
			if r.cancel != nil {
				r.cancel()
			}
			s.saleRuns[id] = seasonRun{Status: "waiting"}
		case "disabled", "unconfigured":
			if r.cancel != nil {
				r.cancel()
			}
			s.saleRuns[id] = seasonRun{Status: "stopped"}
		}
	}
}
func (s *Service) requireSeasonStoppedLocked(id int64) error {
	switch s.saleRuns[id].Status {
	case "waiting", "checking_stock", "sale_ready", "maintenance", "maintenance_failed":
		return errors.New("请先停止套票任务，再修改配置")
	}
	return nil
}

func (s *Service) pauseSeasonForMaintenanceLocked(id int64, authorizationID string) {
	if s.requireSeasonStoppedLocked(id) == nil {
		return
	}
	if cancel := s.saleRuns[id].cancel; cancel != nil {
		cancel()
	}
	s.saleRuns[id] = seasonRun{Status: "maintenance", authorizationID: authorizationID}
}

func (s *Service) advanceSeasonMaintenanceLocked(id int64, run seasonRun, saleStatus string) {
	if saleStatus == "disabled" || saleStatus == "unconfigured" {
		s.saleRuns[id] = seasonRun{Status: "stopped"}
		return
	}
	if run.authorizationID != "" {
		attempt := s.protocols.Attempt(id)
		if attempt.ID != run.authorizationID {
			return
		}
		switch attempt.Status {
		case "confirmed":
			// Wait for the business login tied to this specific authorization.
		case "failed", "expired", "timeout", "cancelled":
			s.finishSeasonStockLocked(id, seasonRun{Status: "maintenance_failed"}, "扫码授权未完成，请重试或停止任务")
			return
		default:
			return
		}
	}
	binding, ok := s.protocols.Bindings()[id]
	businessRun := s.businessRuns[id]
	if !ok || businessRun == nil || !sameBinding(binding, businessRun.binding) || businessRun.busy ||
		(run.authorizationID != "" && binding.Generation != run.authorizationID) {
		return
	}
	cached, err := s.tasks.Business(id)
	if err != nil || cached.Status != "ready" || businessRun.session.Token == "" || binding.Status != "alive" || binding.Paused {
		s.finishSeasonStockLocked(id, seasonRun{Status: "maintenance_failed"}, "业务资料刷新未完成，请重试或停止任务")
		return
	}
	s.saleRuns[id] = seasonRun{Status: "waiting"}
	if saleStatus == "open" {
		s.startSeasonStockLocked(id)
	}
}

func (s *Service) startSeasonStockLocked(id int64) {
	run := s.businessRuns[id]
	if run == nil || run.session.Token == "" || run.session.UserID == "" || s.businessClient == nil {
		s.finishSeasonStockLocked(id, seasonRun{Status: "stock_error"}, "业务会话未就绪，无法查询套票库存")
		return
	}
	current, ok := s.protocols.Bindings()[id]
	if !ok || !sameBinding(run.binding, current) || current.Status != "alive" || current.Paused {
		s.finishSeasonStockLocked(id, seasonRun{Status: "stock_error"}, "微信账号状态已变化，请刷新或重新授权")
		return
	}
	var names []string
	for _, task := range s.tasks.Snapshot().Tasks {
		if task.ID == id {
			names = task.TierNames
			break
		}
	}
	cfg, session, binding := s.session.BusinessConfig, run.session, run.binding
	ctx, cancel := context.WithTimeout(s.ctx, 20*time.Second)
	s.saleRuns[id] = seasonRun{Status: "checking_stock", cancel: cancel, request: ctx}
	s.businessWG.Add(1)
	go func() {
		defer s.businessWG.Done()
		defer cancel()
		stock, err := s.businessClient.SeasonStock(ippool.WithTask(ctx, id), cfg, session)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.saleRuns[id].request != ctx || s.requireTaskSession() != nil {
			return
		}
		current, ok := s.protocols.Bindings()[id]
		if !ok || !sameBinding(binding, current) || current.Status != "alive" || current.Paused {
			s.finishSeasonStockLocked(id, seasonRun{Status: "stock_error"}, "微信账号状态已变化，无法选定套票档位")
			return
		}
		if err != nil || ctx.Err() != nil {
			s.finishSeasonStockLocked(id, seasonRun{Status: "stock_error"}, "实时套票库存查询失败")
			return
		}
		tier := pickSeasonTier(names, stock, rand.Int64N)
		if tier == nil {
			s.finishSeasonStockLocked(id, seasonRun{Status: "no_stock"}, "所选套票档位暂无可用库存")
			return
		}
		s.finishSeasonStockLocked(id, seasonRun{Status: "sale_ready", Tier: tier}, "已按实时库存抽中 "+tier.Name)
	}()
}

func (s *Service) finishSeasonStockLocked(id int64, run seasonRun, message string) {
	s.saleRuns[id] = run
	_ = s.tasks.AppendLog(id, "info", message)
}

func pickSeasonTier(names []string, stock []business.SeasonTierStock, random func(int64) int64) *business.SeasonTierStock {
	counts := make(map[string]int, len(stock))
	for _, row := range stock {
		counts[row.Name]++
	}
	selected := make(map[string]bool, len(names))
	for _, name := range names {
		selected[name] = true
	}
	var total int64
	var candidates []business.SeasonTierStock
	for _, row := range stock {
		if selected[row.Name] && counts[row.Name] == 1 && row.ID > 0 && row.Inventory > 0 {
			candidates = append(candidates, row)
			total += int64(row.Inventory)
		}
	}
	if total == 0 {
		return nil
	}
	offset := random(total)
	for _, row := range candidates {
		if offset < int64(row.Inventory) {
			return &row
		}
		offset -= int64(row.Inventory)
	}
	return nil
}
func (s *Service) SaveSeasonSelection(id int64, tiers, names []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	if err := s.requireSeasonStoppedLocked(id); err != nil {
		return err
	}
	return s.tasks.SaveSelection(id, tiers, names)
}
func (s *Service) StartSeasonTasks(id int64) (StartResult, error) {
	// Refresh immediately before arming; an old successful refresh must not authorize a new start.
	syncErr := s.RefreshSeasonSale()
	s.mu.Lock()
	defer s.mu.Unlock()
	result := StartResult{Started: []int64{}, Skipped: map[int64]string{}}
	if err := s.requireTaskSession(); err != nil {
		return result, err
	}
	status := s.seasonSaleAtLocked(time.Now()).Status
	if syncErr != nil {
		status = "unsynced"
	}
	view := s.taskViewLocked()
	found := false
	for _, t := range view.Tasks {
		if id != 0 && id != t.ID {
			continue
		}
		found = true
		if s.requireSeasonStoppedLocked(t.ID) != nil {
			continue
		}
		if reason := seasonStartIssue(t, view.Catalog, view.ConfigError, status); reason != "" {
			result.Skipped[t.ID] = reason
			continue
		}
		message := "套票任务已启动，等待云端开售时间"
		if status == "open" {
			message = "套票任务已启动，准备查询实时库存"
		}
		if err := s.tasks.AppendLog(t.ID, "info", message); err != nil {
			result.Skipped[t.ID] = "无法保存任务日志"
			continue
		}
		s.saleRuns[t.ID] = seasonRun{Status: "waiting"}
		result.Started = append(result.Started, t.ID)
	}
	s.advanceSeasonLocked(time.Now())
	if id != 0 && !found {
		return result, errors.New("任务不存在")
	}
	return result, nil
}

func seasonStartIssue(t tasks.Task, c tasks.Catalog, configError, status string) string {
	var reasons []string
	if t.ProtocolStatus != "alive" || t.Paused {
		reasons = append(reasons, "微信账号未授权或不在线")
	} else if t.BusinessStatus != "ready" {
		reasons = append(reasons, "业务资料未就绪，请刷新任务")
	}
	if len(t.ViewerNames) != 2 || strings.TrimSpace(t.ViewerNames[0]) == "" || strings.TrimSpace(t.ViewerNames[1]) == "" {
		reasons = append(reasons, "请填写两位观演人的姓名")
	}
	if t.ShippingAddress == nil {
		reasons = append(reasons, "未填写收货地址")
	}
	if configError != "" {
		reasons = append(reasons, configError)
	} else if err := c.ValidateTiers(t.TierNames); err != nil {
		reasons = append(reasons, err.Error())
	}
	switch status {
	case "waiting", "open":
	case "unsynced":
		reasons = append(reasons, "无法同步云端套票开售配置")
	case "disabled":
		reasons = append(reasons, "云端已停用套票开售")
	default:
		reasons = append(reasons, "等待云端配置有效的套票开售时间")
	}
	return strings.Join(reasons, "；")
}
func (s *Service) StopSeasonTasks(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	for taskID := range s.saleRuns {
		if (id == 0 || id == taskID) && s.requireSeasonStoppedLocked(taskID) != nil {
			if cancel := s.saleRuns[taskID].cancel; cancel != nil {
				cancel()
			}
			s.saleRuns[taskID] = seasonRun{Status: "stopped"}
			if s.ipPool != nil {
				s.ipPool.Release(taskID)
			}
			_ = s.tasks.AppendLog(taskID, "info", "套票任务已停止")
		}
	}
	return nil
}
