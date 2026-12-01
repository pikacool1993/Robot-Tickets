package agent

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

type seasonOrderUpload struct {
	OrderID      string    `json:"order_id"`
	TaskID       int64     `json:"task_id"`
	MatchID      string    `json:"match_id"`
	MatchName    string    `json:"match_name"`
	TicketCount  int       `json:"ticket_count"`
	Tiers        []string  `json:"tiers"`
	CreatedAt    time.Time `json:"created_at"`
	DetailStatus string    `json:"detail_status"`
	Viewers      []struct {
		Name string `json:"name"`
	} `json:"viewers"`
}

type pendingSeasonUpload struct {
	Order    seasonOrderUpload
	Failures int
	RetryAt  time.Time
}

func seasonSyncOwner(server, agent, instance string) string {
	return fmt.Sprintf("season-order-upload.v1.%x.", sha256.Sum256([]byte(server+"\x00"+agent+"\x00"+instance)))
}

func (s *Service) saveSeasonOrder(owner string, saleAt time.Time, record SeasonOrder, raw []byte) error {
	upload := seasonOrderUpload{
		OrderID: record.ID, TaskID: record.TaskID, MatchID: fmt.Sprintf("season:%d", saleAt.Unix()),
		MatchName: record.SaleName, TicketCount: len(record.ViewerNames), Tiers: []string{record.TierName},
		CreatedAt: record.CreatedAt, DetailStatus: "unavailable",
	}
	for _, name := range record.ViewerNames {
		upload.Viewers = append(upload.Viewers, struct {
			Name string `json:"name"`
		}{Name: name})
	}
	pending, err := json.Marshal(pendingSeasonUpload{Order: upload})
	if err != nil {
		return err
	}
	return s.store.PutTogether(map[string][]byte{seasonOrderPrefix + record.ID: raw, owner + record.ID: pending})
}

func (s *Service) syncCloudSeasonOrder() {
	s.mu.Lock()
	if s.requireTaskSession() != nil || s.client == nil {
		s.mu.Unlock()
		return
	}
	client, session := s.client, s.session
	owner := seasonSyncOwner(s.state.ServerURL, session.Agent.ID, s.state.InstanceID)
	s.mu.Unlock()

	records, err := s.store.ListPrefix(owner)
	if err != nil {
		return
	}
	var key string
	var next pendingSeasonUpload
	now := time.Now()
	for candidate, raw := range records {
		var pending pendingSeasonUpload
		if json.Unmarshal(raw, &pending) != nil || now.Before(pending.RetryAt) {
			continue
		}
		if key == "" || pending.Order.CreatedAt.Before(next.Order.CreatedAt) {
			key, next = candidate, pending
		}
	}
	if key == "" {
		return
	}

	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	err = client.Call(ctx, "POST", "/orders", session.Token, next.Order, nil)
	if err == nil {
		_ = s.store.Delete(key)
		return
	}
	next.Failures++
	next.RetryAt = time.Now().Add(syncRetryDelay(next.Failures))
	raw, err := json.Marshal(next)
	if err == nil {
		_ = s.store.Put(key, raw)
	}
}
