package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	protocol "robot/apps/cloud-server/pkg/clientprotocol"
	"robot/apps/local-agent-season/internal/business"
	"robot/apps/local-agent-season/internal/cloud"
	"robot/apps/local-agent-season/internal/protocols"
	"robot/apps/local-agent-season/internal/store"
	"robot/apps/local-agent-season/internal/tasks"
)

type testSeasonBindings struct {
	protocolRuntime
	bindings map[int64]protocols.Binding
}

func (r testSeasonBindings) Bindings() map[int64]protocols.Binding { return r.bindings }

func (r testSeasonBindings) ResumeTask(id int64) error {
	binding := r.bindings[id]
	binding.Paused = false
	r.bindings[id] = binding
	return nil
}

type testSeasonStock struct {
	businessAPI
}

func (testSeasonStock) RefreshWithLogin(context.Context, business.Config, string, business.Session, func(context.Context) (string, error), func(string, string), func(business.Session)) (business.Session, []business.Person, error) {
	return business.Session{Token: "test-ticket-token", UserID: "1"}, nil, nil
}

func (testSeasonStock) SeasonStock(context.Context, business.Config, business.Session) ([]business.SeasonTierStock, error) {
	return []business.SeasonTierStock{
		{ID: 56, Name: "S", Inventory: 0},
		{ID: 99, Name: "A", Inventory: 2},
		{ID: 58, Name: "B", Inventory: 100},
	}, nil
}

func TestPickSeasonTierWeights(t *testing.T) {
	stock := []business.SeasonTierStock{
		{ID: 57, Name: "A", Inventory: 2},
		{ID: 56, Name: "S", Inventory: 8},
		{ID: 58, Name: "B", Inventory: 99},
		{ID: 59, Name: "C", Inventory: 0},
	}
	for offset, want := range []string{"A", "A", "S", "S", "S", "S", "S", "S", "S", "S"} {
		tier := pickSeasonTier([]string{"S", "C", "A"}, stock, func(total int64) int64 {
			if total != 10 {
				t.Fatalf("total weight = %d, want 10", total)
			}
			return int64(offset)
		})
		if tier == nil || tier.Name != want {
			t.Fatalf("offset %d: got %+v, want %s", offset, tier, want)
		}
	}
	if tier := pickSeasonTier([]string{"C", "missing"}, stock, func(int64) int64 {
		t.Fatal("draw attempted without stock")
		return 0
	}); tier != nil {
		t.Fatalf("unexpected tier %+v", tier)
	}
}

func TestSeasonBatchReadinessAndCloudReschedule(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0700); err != nil {
		t.Fatal(err)
	}
	catalog := []byte(`{"season":2026,"tiers":[{"name":"A"},{"name":"S"}]}`)
	if err := os.WriteFile(filepath.Join(root, "config", "season-ticket-catalog.json"), catalog, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	taskStore, err := tasks.New(root, db)
	if err != nil {
		t.Fatal(err)
	}
	configured, err := taskStore.Create()
	if err != nil {
		t.Fatal(err)
	}
	incomplete, err := taskStore.Create()
	if err != nil {
		t.Fatal(err)
	}
	b := protocols.Binding{Protocol: "wechat", Status: "alive", Account: protocols.Account{Ref: "one"}}
	if err := taskStore.SaveBusiness(configured.ID, tasks.BusinessData{Account: "wechat:one", Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if err := taskStore.SaveAddress(configured.ID, &tasks.ShippingAddress{Form: tasks.AddressForm{Province: "四川省", City: "成都市", District: "测试区", Address: "测试路1号", Name: "测试收件人", Phone: "13800000000"}}); err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{9}, 32)
	keys := protocol.Keyring{"client-v1": key}
	started := time.Now()
	responses := make(chan protocol.SeasonSaleSnapshot, 3)
	for _, saleAt := range []time.Time{started.Add(time.Minute), started.Add(2 * time.Minute), started.Add(-time.Minute)} {
		responses <- protocol.SeasonSaleSnapshot{SeasonSale: protocol.SeasonSale{Name: "测试套票", Enabled: true, SaleAt: saleAt}, UnixMillis: started.UnixMilli()}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/agent/v1/season-sale" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("unexpected sale request")
			w.WriteHeader(400)
			return
		}
		select {
		case response := <-responses:
			raw, _ := json.Marshal(map[string]any{"code": "ok", "data": response})
			env, e := keys.Seal("client-v1", raw)
			if e != nil {
				t.Error(e)
				w.WriteHeader(500)
				return
			}
			_ = json.NewEncoder(w).Encode(env)
		default:
			t.Error("unexpected extra sale request")
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	client, err := cloud.New(protocol.Config{Version: 1, ServerURL: srv.URL, TransportKeyID: "client-v1", TransportKey: base64.StdEncoding.EncodeToString(key), ExportID: "test", IssuedAt: started})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	s := &Service{ctx: context.Background(), client: client, session: &cloud.Session{Token: "test-token", ExpiresAt: started.Add(time.Hour)}, state: State{LoggedIn: true, AuthProtocol: "wechat"}, tasks: taskStore, protocols: testSeasonBindings{bindings: map[int64]protocols.Binding{configured.ID: b}}, saleRuns: map[int64]seasonRun{}}
	s.businessClient = testSeasonStock{}
	s.businessRuns = map[int64]*businessRun{
		configured.ID: {binding: b, cancel: func() {}, session: business.Session{Token: "test-ticket-token", UserID: "1"}},
	}
	s.session.BusinessConfig = business.Config{Ready: true, AppID: business.AppID, DeviceType: "ios", Template: &business.Template{
		UserAgent: "test", Referer: "https://servicewechat.com/" + business.AppID + "/1/page-frame.html",
		E: map[string]any{}, S: map[string]any{"platform": "ios"}, V: "1",
	}}
	tiers, names := []string{"S", "A"}, []string{"张三", "李四"}
	if err := s.SaveSeasonSelection(configured.ID, tiers, names); err != nil {
		t.Fatal(err)
	}
	result, err := s.StartSeasonTasks(0)
	if err != nil || !reflect.DeepEqual(result.Started, []int64{configured.ID}) || !strings.Contains(result.Skipped[incomplete.ID], "观演人") {
		t.Fatalf("unexpected launch: %+v, %v", result, err)
	}
	if err := s.SaveSeasonSelection(configured.ID, []string{"A"}, names); err == nil {
		t.Fatal("waiting task was editable")
	}
	if err := s.SaveTaskAddress(configured.ID, nil); err == nil {
		t.Fatal("waiting task address could be cleared")
	}
	if err := s.RefreshSeasonSale(); err != nil {
		t.Fatal(err)
	}
	view, err := s.TaskView()
	if err != nil || view.Runs[configured.ID].Status != "waiting" || !reflect.DeepEqual(view.Tasks[0].TierNames, tiers) || view.Sale.SaleAt.Sub(started) != 2*time.Minute {
		t.Fatalf("reschedule or selection lost: %+v %v", view.Sale, err)
	}
	if err := s.RefreshReferencePeople(configured.ID); err != nil {
		t.Fatal(err)
	}
	s.businessWG.Wait()
	view, err = s.TaskView()
	if err != nil || view.Runs[configured.ID].Status != "waiting" {
		t.Fatalf("refresh should restore waiting task: %+v, %v", view.Runs, err)
	}
	if err := s.RefreshSeasonSale(); err != nil {
		t.Fatal(err)
	}
	s.businessWG.Wait()
	view, err = s.TaskView()
	picked := view.Runs[configured.ID]
	if err != nil || picked.Status != "sale_ready" || picked.Tier == nil || picked.Tier.ID != 99 || picked.Tier.Name != "A" {
		t.Fatalf("task did not reach sale boundary: %+v, %v", view.Runs, err)
	}
	if err := s.StopSeasonTasks(configured.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSeasonSelection(configured.ID, []string{"A"}, names); err != nil {
		t.Fatalf("stopped task should be editable: %v", err)
	}
	s.resetSaleLocked()
	bindings := s.protocols.Bindings()
	b.Paused = true
	bindings[configured.ID] = b
	if err := s.RefreshReferencePeople(configured.ID); err != nil {
		t.Fatalf("refresh should recover online paused account: %v", err)
	}
	s.businessWG.Wait()
	view, err = s.TaskView()
	if err != nil || len(view.Runs) != 0 || view.Tasks[0].Paused || view.Tasks[0].BusinessStatus != "ready" {
		t.Fatalf("account should be ready without resuming sale execution: %+v, %v", view, err)
	}
	s.saleRuns[configured.ID] = seasonRun{Status: "waiting"}
	if err := s.RefreshReferencePeople(configured.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.StopSeasonTasks(configured.ID); err != nil {
		t.Fatal(err)
	}
	s.businessWG.Wait()
	view, err = s.TaskView()
	if err != nil || view.Runs[configured.ID].Status != "stopped" {
		t.Fatalf("explicit stop must win over refresh completion: %+v, %v", view.Runs, err)
	}
}
