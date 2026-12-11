package agent

import (
	"context"
	"robot/apps/local-agent/internal/business"
	"testing"
)

func TestAccountRestrictionCheckDoesNotGateBusinessReadiness(t *testing.T) {
	s, runs, _ := autoRefreshFixture(t, 1)
	run := runs[0]
	release := make(chan struct{}, 1)
	s.businessClient = &refreshAPIStub{
		call: successRefresh(t, run.people),
		checkRestriction: func(ctx context.Context) (business.AccountRestriction, error) {
			select {
			case <-release:
				return business.RestrictionBlocked, nil
			case <-ctx.Done():
				return business.RestrictionUnknown, ctx.Err()
			}
		},
	}
	s.mu.Lock()
	s.startBusinessLocked(run.task.ID, run.business, false)
	s.mu.Unlock()
	waitRefresh(t, s, func() bool {
		data, _ := s.tasks.Business(run.task.ID)
		return data.Status == "ready" && data.Usable && data.AccountRestriction == ""
	})
	release <- struct{}{}
	waitRefresh(t, s, func() bool {
		data, _ := s.tasks.Business(run.task.ID)
		return data.Status == "ready" && data.Usable && data.AccountRestriction == business.RestrictionBlocked
	})
	view, err := s.TaskView()
	if err != nil || len(view.Tasks) != 1 || view.Tasks[0].AccountRestriction != business.RestrictionBlocked {
		t.Fatalf("task view missing restriction result: %v", err)
	}
	for _, entry := range view.Tasks[0].Logs {
		if entry.Text == "该账号已被俱乐部拉黑" {
			return
		}
	}
	t.Fatal("restriction was not logged")
}
