package agent

import (
	"time"

	"robot/apps/local-agent/internal/inventory"
)

func (s *Service) startDirectOrderLocked(id int64, r *inventoryRun, now, start time.Time) {
	// Use the existing first-attempt window before opening, then submit as soon as available.
	if r.target.Before(r.match.SaleAt) {
		r.target = r.match.SaleAt
	}
	if r.target.Before(now) {
		r.target = now
	}
	r.early = false
	r.message = "等待使用本地预设票区直接下单"
	_ = s.tasks.AppendLog(id, "info", "直接下单已启动，使用本地预设票区")
	deadline := start.Add(r.target.Sub(now))
	s.inventory.wg.Add(1)
	go func() {
		defer s.inventory.wg.Done()
		if !waitInventory(r.ctx, time.Until(deadline)) {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.validInventoryLocked(id, r) && r.status == "waiting" {
			s.stageDirectOrderLocked(id, r)
		}
	}()
}

func (s *Service) stageDirectOrderLocked(id int64, r *inventoryRun) {
	if len(r.defaults) == 0 {
		s.stopInventoryLocked(id, "paused", "本地预设中没有符合任务座位要求的票区")
		return
	}
	region := r.defaults[inventory.Random(int64(len(r.defaults)))]
	r.plan = &inventory.Plan{
		Parts:      []inventory.Allocation{{Region: region, Quantity: len(r.task.PeopleSelected)}},
		Source:     inventory.DirectOrderSource,
		MatchID:    r.match.ID,
		ObservedAt: s.calibratedNowLocked(),
	}
	s.queueExecutionLog(id, "info", "直接下单选中预设票区："+inventoryPlanLabel(*r.plan))
	s.stageInventoryOrderLocked(id, r)
}
