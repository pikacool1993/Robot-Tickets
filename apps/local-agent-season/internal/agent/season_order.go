package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"robot/apps/local-agent-season/internal/business"
	"robot/apps/local-agent-season/internal/feishunotify"
	"robot/apps/local-agent-season/internal/tasks"
)

const seasonOrderPrefix = "season-order.v1."

type SeasonOrder struct {
	ID          string    `json:"id"`
	TaskID      int64     `json:"taskId"`
	SaleName    string    `json:"saleName"`
	TierName    string    `json:"tierName"`
	ViewerNames []string  `json:"viewerNames"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (s *Service) GetSeasonOrders() ([]SeasonOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return nil, err
	}
	records, err := s.store.ListPrefix(seasonOrderPrefix)
	if err != nil {
		return nil, err
	}
	orders := make([]SeasonOrder, 0, len(records))
	for _, raw := range records {
		var order SeasonOrder
		if err := json.Unmarshal(raw, &order); err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	sort.Slice(orders, func(i, j int) bool {
		if orders[i].CreatedAt.Equal(orders[j].CreatedAt) {
			return orders[i].ID > orders[j].ID
		}
		return orders[i].CreatedAt.After(orders[j].CreatedAt)
	})
	return orders, nil
}

func matchSeasonMembers(names []string, candidates []business.SeasonMember) ([]business.SeasonMember, error) {
	if len(names) != 2 {
		return nil, errors.New("请填写两位观演人")
	}
	selected := make([]business.SeasonMember, 2)
	for index, name := range names {
		count := 0
		for _, member := range candidates {
			if strings.TrimSpace(member.Name) != strings.TrimSpace(name) || member.Self != (index == 0) {
				continue
			}
			count++
			selected[index] = member
		}
		switch {
		case count == 0 && index == 0:
			return nil, errors.New("第一观演人必须是购票账号本人")
		case count == 0:
			return nil, errors.New("第二观演人未在该档位的实时名单中找到")
		case count > 1:
			return nil, fmt.Errorf("第%d位观演人匹配到多条同名记录", index+1)
		case selected[index].Disabled2 || (index != 0 && selected[index].Disabled):
			return nil, fmt.Errorf("第%d位观演人不可购买该档位", index+1)
		}
	}
	if selected[0].ID == selected[1].ID {
		return nil, errors.New("两位观演人必须是不同成员，请核对同名记录")
	}
	return selected, nil
}

func (s *Service) startSeasonOrderLocked(task tasks.Task, tier business.SeasonTierStock, account *businessRun) {
	id := task.ID
	if task.ShippingAddress == nil {
		s.finishSeasonStockLocked(id, seasonRun{Status: "member_error"}, "未填写收货地址")
		return
	}
	cfg, session, binding := s.session.BusinessConfig, account.session, account.binding
	ctx, cancel := context.WithCancel(s.ctx)
	sale := s.sale.SeasonSale
	orderOwner := seasonSyncOwner(s.state.ServerURL, s.session.Agent.ID, s.state.InstanceID)
	address := task.ShippingAddress.Form
	names := append([]string(nil), task.ViewerNames...)
	previous := s.saleRuns[id]
	previous.Status, previous.Tier = "checking_members", &tier
	previous.request, previous.cancel = ctx, cancel
	s.saleRuns[id] = previous
	s.businessWG.Add(1)
	go func() {
		defer s.businessWG.Done()
		defer cancel()
		lookup, done := context.WithTimeout(s.taskNetworkContext(ctx, id), 15*time.Second)
		candidates, err := s.businessClient.SeasonMembers(lookup, cfg, session, tier.ID)
		lookupErr := lookup.Err()
		done()
		s.mu.Lock()
		if s.saleRuns[id].request != ctx || s.requireTaskSession() != nil {
			s.mu.Unlock()
			return
		}
		if s.seasonSaleAtLocked(time.Now()).Status != "open" {
			s.saleRuns[id] = seasonRun{Status: "waiting"}
			s.mu.Unlock()
			return
		}
		current, ok := s.protocols.Bindings()[id]
		if !ok || !sameBinding(current, binding) || current.Paused || current.Status != "alive" {
			s.finishSeasonStockLocked(id, seasonRun{Status: "stock_error"}, "微信账号状态已变化，请刷新任务")
			s.mu.Unlock()
			return
		}
		var apiError *business.APIError
		if s.pauseExpiredSeasonSessionLocked(id, err) {
			s.mu.Unlock()
			return
		}
		if errors.As(err, &apiError) && apiError.HTTP == 200 && apiError.Code == 2 {
			s.finishSeasonStockLocked(id, seasonRun{Status: "member_error"}, "购票账号需完成实名认证")
			s.mu.Unlock()
			return
		}
		if err != nil || lookupErr != nil {
			s.retrySeasonOrderLocked(id, time.Second, "实时观演人", seasonFailureMessage("实时观演人查询失败，继续监控库存", err))
			s.mu.Unlock()
			return
		}
		s.clearSeasonRetryLocked(id, "实时观演人")
		members, err := matchSeasonMembers(names, candidates)
		if err != nil {
			s.finishSeasonStockLocked(id, seasonRun{Status: "member_error"}, err.Error())
			s.mu.Unlock()
			return
		}
		run := s.saleRuns[id]
		run.Status = "waiting_order"
		run.Tier = &tier
		s.saleRuns[id] = run
		target := run.orderTarget
		if time.Until(target) > 0 {
			_ = s.tasks.AppendLog(id, "info", "成员资料已就绪，等待首次提交")
		}
		s.mu.Unlock()

		if !target.IsZero() {
			if delay := time.Until(target); delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}

		s.mu.Lock()
		if s.saleRuns[id].request != ctx || s.requireTaskSession() != nil {
			s.mu.Unlock()
			return
		}
		if s.seasonSaleAtLocked(time.Now()).Status != "open" {
			s.saleRuns[id] = seasonRun{Status: "waiting"}
			s.mu.Unlock()
			return
		}
		current, ok = s.protocols.Bindings()[id]
		if !ok || !sameBinding(current, binding) || current.Paused || current.Status != "alive" {
			s.finishSeasonStockLocked(id, seasonRun{Status: "stock_error", Tier: &tier}, "微信账号状态已变化，请刷新任务")
			s.mu.Unlock()
			return
		}
		if s.seasonSubmitting == nil {
			s.seasonSubmitting = map[int64]bool{}
		}
		s.seasonSubmitting[id] = true
		at := s.seasonSaleAtLocked(time.Now()).Now
		run = s.saleRuns[id]
		_ = s.tasks.AppendLog(id, "info", "正在提交套票订单："+tier.Name)
		run.Status = "submitting_order"
		run.Tier = &tier
		run.infoLoaded = true
		s.saleRuns[id] = run
		s.mu.Unlock()

		// A stop request prevents another round. The submitted request can still return an order ID.
		submit, stop := context.WithTimeout(s.taskNetworkContext(context.WithoutCancel(ctx), id), 15*time.Second)
		result, err := s.businessClient.CreateSeasonOrder(submit, cfg, session, tier.ID, members, business.SeasonOrderAddress(address), at)
		stop()

		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.seasonSubmitting, id)
		run = s.saleRuns[id]
		if err == nil && result.ID != "" {
			record := SeasonOrder{ID: result.ID, TaskID: id, SaleName: sale.Name, TierName: tier.Name, ViewerNames: names, CreatedAt: at}
			_ = s.tasks.AppendLog(id, "success", "套票订单已创建："+record.ID+" · "+tier.Name)
			raw, saveErr := json.Marshal(record)
			if saveErr == nil {
				saveErr = s.saveSeasonOrder(orderOwner, sale.SaleAt, record, raw)
			}
			if s.alarm != nil && s.state.LoggedIn && s.session != nil {
				s.alarm.Trigger(fmt.Sprintf("%s:%d:%s", orderOwner, id, result.ID), false)
			}
			if s.feishu != nil && s.session != nil && s.state.LoggedIn {
				s.feishu.Enqueue(feishunotify.Event{
					ID:   fmt.Sprintf("season-order:%s:%d:%s", orderOwner, id, result.ID),
					Kind: "order_created",
					Text: fmt.Sprintf("【套票订单创建成功】\n客户端：%s\n任务：#%d\n开售：%s\n套票档位：%s\n观演人：%s\n订单号：%s", s.state.ClientNumber, id, sale.Name, tier.Name, strings.Join(names, "、"), result.ID),
				})
			}
			status := "order_created"
			if saveErr != nil {
				status = "order_save_error"
				_ = s.tasks.AppendLog(id, "warning", "套票订单本地保存失败："+record.ID)
			}
			if run.request == ctx {
				s.saleRuns[id] = seasonRun{Status: status, Tier: &tier, OrderID: record.ID}
			}
			return
		}
		if run.request != ctx || s.requireTaskSession() != nil {
			return
		}
		if run.Status == "stopping_order" {
			s.finishSeasonStockLocked(id, seasonRun{Status: "stopped"}, "套票任务已停止")
			return
		}
		if s.seasonSaleAtLocked(time.Now()).Status != "open" || s.sale.Name != sale.Name || !s.sale.SaleAt.Equal(sale.SaleAt) {
			s.saleRuns[id] = seasonRun{Status: "waiting"}
			s.advanceSeasonLocked(time.Now())
			return
		}
		if s.pauseExpiredSeasonSessionLocked(id, err) {
			return
		}
		message := "套票下单结果未确认，继续监控库存"
		if result.StockShortage {
			message = "套票库存不足，继续监控库存"
		} else if result.Message != "" && errors.As(err, &apiError) && !business.IsTokenExpired(err) {
			message = "套票下单失败，继续监控库存"
		}
		message = seasonFailureMessage(message, err)
		if result.Message != "" {
			message += " · " + result.Message
		}
		s.retrySeasonOrderLocked(id, result.RetryAfter, "套票下单", message)
	}()
}

func (s *Service) retrySeasonOrderLocked(id int64, delay time.Duration, stage, message string) {
	if delay <= 0 {
		delay = time.Second
	}
	s.recordSeasonRetryLocked(id, stage, message)
	run := s.saleRuns[id]
	run.resumeAt = time.Now().Add(delay)
	s.saleRuns[id] = run
	s.scheduleSeasonStockLocked(id, delay)
}
