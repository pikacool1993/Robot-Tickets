package agent

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	protocol "robot/apps/cloud-server/pkg/clientprotocol"
	"robot/apps/local-agent-season/internal/cloud"
	"robot/apps/local-agent-season/internal/store"
)

func TestSeasonOrderUploadRetriesForOriginalOwner(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	keys := protocol.Keyring{"client-v1": key}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/agent/v1/orders" || r.Header.Get("Authorization") != "Bearer token" {
			t.Error("unexpected upload request")
			w.WriteHeader(400)
			return
		}
		var envelope protocol.Envelope
		if err := json.NewDecoder(r.Body).Decode(&envelope); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		plain, err := keys.Open(envelope)
		var order seasonOrderUpload
		if err != nil || json.Unmarshal(plain, &order) != nil || order.OrderID != "sample-order" ||
			order.MatchID != "season:1700000000" || order.MatchName != "套票" || order.TaskID != 3 ||
			order.TicketCount != 2 || len(order.Tiers) != 1 || order.Tiers[0] != "A类套票" ||
			len(order.Viewers) != 2 || order.Viewers[0].Name != "甲" || order.DetailStatus != "unavailable" {
			t.Error("invalid season order upload")
		}
		code := "ok"
		if calls.Add(1) == 1 {
			code = "internal_error"
		}
		payload, _ := json.Marshal(map[string]any{"code": code})
		reply, err := keys.Seal("client-v1", payload)
		if err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		if code != "ok" {
			w.WriteHeader(500)
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	defer server.Close()
	client, err := cloud.New(protocol.Config{Version: 1, ServerURL: server.URL, TransportKeyID: "client-v1",
		TransportKey: base64.StdEncoding.EncodeToString(key), ExportID: "test", IssuedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	session := &cloud.Session{Token: "token", ExpiresAt: time.Now().Add(time.Hour)}
	session.Agent.ID = "agent"
	service := &Service{ctx: t.Context(), store: db, client: client, session: session, state: State{LoggedIn: true, ServerURL: server.URL, InstanceID: "instance"}}
	owner := seasonSyncOwner(server.URL, "agent", "instance")
	record := SeasonOrder{ID: "sample-order", TaskID: 3, SaleName: "套票", TierName: "A类套票", ViewerNames: []string{"甲", "乙"}, CreatedAt: time.Now()}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.saveSeasonOrder(owner, time.Unix(1700000000, 0), record, raw); err != nil {
		t.Fatal(err)
	}
	service.syncCloudSeasonOrder()
	service.syncCloudSeasonOrder()
	if calls.Load() != 1 {
		t.Fatal("failed upload did not back off")
	}
	pending, err := db.Get(owner + record.ID)
	var entry pendingSeasonUpload
	if err != nil || json.Unmarshal(pending, &entry) != nil || entry.Failures != 1 {
		t.Fatal("failed upload was not saved for retry")
	}
	entry.RetryAt = time.Time{}
	retry, _ := json.Marshal(entry)
	if err := db.Put(owner+record.ID, retry); err != nil {
		t.Fatal(err)
	}
	session.Agent.ID = "other"
	service.syncCloudSeasonOrder()
	if calls.Load() != 1 {
		t.Fatal("another agent uploaded the order")
	}
	session.Agent.ID = "agent"
	service.syncCloudSeasonOrder()
	service.syncCloudSeasonOrder()
	if calls.Load() != 2 {
		t.Fatal("successful retry was not acknowledged")
	}
	orders, err := service.GetSeasonOrders()
	if err != nil || len(orders) != 1 || orders[0].ID != record.ID {
		t.Fatal("upload removed the local order")
	}
}
