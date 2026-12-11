package agent

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"robot/apps/local-agent/internal/business"
	"robot/apps/local-agent/internal/inventory"
	"robot/apps/local-agent/internal/orders"
	"robot/apps/local-agent/internal/tasks"
)

func TestBatchOrderModePersistsForNextStart(t *testing.T) {
	s, runs, _ := orderFixture(t, 2)
	runs[0].task.DirectOrder = true
	for _, direct := range []bool{true, false} {
		if count, err := s.SaveDirectOrder(0, direct); err != nil || count != len(runs) {
			t.Fatalf("batch mode update saved %d tasks: %v", count, err)
		}
		reopened, err := tasks.New(t.TempDir(), s.store)
		if err != nil {
			t.Fatal(err)
		}
		for _, task := range reopened.Snapshot().Tasks {
			if task.DirectOrder != direct {
				t.Fatal("batch mode was not persisted")
			}
		}
		if !runs[0].task.DirectOrder || runs[1].task.DirectOrder {
			t.Fatal("batch update changed an active run's mode")
		}
	}
}

func TestDirectOrderRetriesPresetAndPausesOnUnknownResult(t *testing.T) {
	s, runs, _ := orderFixture(t, 1)
	r := runs[0]
	id := r.task.ID
	r.task.DirectOrder, r.task.AllowCross = true, true
	r.task.PeopleSelected = []string{"12", "13"}
	second := r.people[0]
	second.ID, second.UID, second.Name = "13", "35", "second-viewer"
	r.people = append(r.people, second)
	if err := r.prepareOrderPeople(); err != nil {
		t.Fatal(err)
	}
	preset := inventory.Region{ID: 1, Group: 1, Estate: 1, Name: "109", Price: "100.00"}
	r.defaults = r.stockMatcher().DirectRegions([]inventory.Region{preset})
	if len(r.defaults) != 1 {
		t.Fatal("zero-count preset should be a direct-order candidate")
	}
	r.status, r.plan = "waiting", nil
	var sends atomic.Int32
	s.businessClient = &stockStub{query: func(context.Context, business.Config, business.Session, string) ([]byte, error) {
		t.Error("direct mode queried live stock")
		return nil, context.Canceled
	}}
	s.orderClient = orderSenderFunc(func(_ context.Context, _ business.Config, _ business.Session, _ string, body any) (business.OrderResult, error) {
		var req orders.Request
		raw, err := body.(business.OrderJSONBody).OrderJSON()
		if err != nil || json.Unmarshal(raw, &req) != nil || len(req.Users) != 2 || len(req.Regions) != 1 ||
			req.Regions[0].Estate != preset.Estate || req.Regions[0].Quantity != 2 || req.Regions[0].Count != 0 {
			t.Error("expected both people in a single preset region with original count")
		}
		if sends.Add(1) == 1 {
			return business.OrderResult{Code: 3, Delay: time.Millisecond}, nil
		}
		return business.OrderResult{}, context.DeadlineExceeded
	})
	s.mu.Lock()
	broadcast := preset
	broadcast.Count = 20
	s.deliverInventoryLocked(99, []inventory.Region{broadcast}, time.Now())
	if r.plan != nil || r.status != "waiting" {
		s.mu.Unlock()
		t.Fatal("direct mode reacted to a live stock broadcast")
	}
	s.stageDirectOrderLocked(id, r)
	s.mu.Unlock()
	waitRefresh(t, s, func() bool {
		return r.status == "order_verifying"
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	if sends.Load() != 2 || s.inventory.pending[id] == nil || r.plan.Source != inventory.DirectOrderSource {
		t.Fatal("expected one preset retry followed by order verification")
	}
}
