package agent

import (
	"context"
	"testing"
	"time"

	"robot/apps/local-agent-season/internal/business"
	"robot/apps/local-agent-season/internal/cloud"
	"robot/apps/local-agent-season/internal/protocols"
	"robot/apps/local-agent-season/internal/store"
	"robot/apps/local-agent-season/internal/tasks"
	"robot/apps/local-agent-season/internal/userkey"
)

type restrictionTestClient struct {
	testSeasonStock
	peopleReady, checkReady chan struct{}
}

func (c restrictionTestClient) RefreshWithLogin(ctx context.Context, _ business.Config, _ string, _ business.Session, _ func(context.Context) (string, error), _ func(string, string), onLogin func(business.Session)) (business.Session, []business.Person, error) {
	session := business.Session{Token: "test-ticket-token", UserID: "1"}
	onLogin(session)
	select {
	case <-c.peopleReady:
		return session, []business.Person{{ID: "1", Name: "球迷"}}, nil
	case <-ctx.Done():
		return session, nil, ctx.Err()
	}
}

func (c restrictionTestClient) CheckAccountRestriction(ctx context.Context, _ business.Config, _ business.Session, _ func(context.Context) (userkey.Material, error)) (business.AccountRestriction, error) {
	select {
	case <-c.checkReady:
		return business.RestrictionBlocked, nil
	case <-ctx.Done():
		return business.RestrictionUnknown, ctx.Err()
	}
}

func TestAccountRestrictionAndReferenceListCompleteIndependently(t *testing.T) {
	for _, first := range []string{"restriction", "people"} {
		t.Run(first, func(t *testing.T) {
			root := t.TempDir()
			db, err := store.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			taskStore, err := tasks.New(root, db)
			if err != nil {
				t.Fatal(err)
			}
			task, err := taskStore.Create()
			if err != nil {
				t.Fatal(err)
			}
			cfg := business.Config{Ready: true, AppID: business.AppID, DeviceType: "ios", Template: &business.Template{
				UserAgent: "test", Referer: "https://servicewechat.com/" + business.AppID + "/1/page-frame.html",
				E: map[string]any{}, S: map[string]any{"platform": "ios"}, V: "1",
			}}
			binding := protocols.Binding{Protocol: "wechat", Status: "alive", Generation: "test"}
			client := restrictionTestClient{peopleReady: make(chan struct{}), checkReady: make(chan struct{})}
			ctx, cancel := context.WithCancel(t.Context())
			s := &Service{
				ctx: ctx, tasks: taskStore, businessClient: client, businessRuns: map[int64]*businessRun{},
				protocols: testSeasonBindings{bindings: map[int64]protocols.Binding{task.ID: binding}},
				state:     State{LoggedIn: true, AuthProtocol: "wechat"},
				session:   &cloud.Session{ExpiresAt: time.Now().Add(time.Hour), BusinessConfig: cfg},
			}
			defer func() {
				cancel()
				s.businessWG.Wait()
			}()
			s.mu.Lock()
			err = s.startReferenceLocked(task.ID, binding, false)
			s.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if first == "restriction" {
				close(client.checkReady)
				waitForReferenceState(t, taskStore, task.ID, "loading", business.RestrictionBlocked)
				close(client.peopleReady)
			} else {
				close(client.peopleReady)
				waitForReferenceState(t, taskStore, task.ID, "ready", "")
				close(client.checkReady)
			}
			s.businessWG.Wait()
			view := s.taskViewLocked()
			got := view.Tasks[0]
			if got.BusinessStatus != "ready" || len(got.People) != 1 || got.AccountRestriction != business.RestrictionBlocked {
				t.Fatal("task view did not retain both results")
			}
			for _, entry := range got.Logs {
				if entry.Text == "该账号已被俱乐部拉黑" {
					return
				}
			}
			t.Fatal("restriction was not logged")
		})
	}
}

func waitForReferenceState(t *testing.T, ts *tasks.Service, id int64, status string, restriction business.AccountRestriction) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := ts.Business(id)
		if err != nil {
			t.Fatal(err)
		}
		if data.Status == status && data.AccountRestriction == restriction {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for reference status %q and restriction %q", status, restriction)
}
