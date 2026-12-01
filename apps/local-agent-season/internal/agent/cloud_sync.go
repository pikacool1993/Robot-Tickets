package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"
)

type taskSnapshotItem struct {
	ID     int64  `json:"task_id"`
	Status string `json:"authorization_status"`
}
type taskSnapshot struct {
	Revision int64              `json:"revision"`
	Tasks    []taskSnapshotItem `json:"tasks"`
}
type taskSyncState struct {
	Snapshot taskSnapshot
	Sent     int64
	Failures int
	RetryAt  time.Time
}

func (s *Service) cloudSyncLoop() {
	defer close(s.cloudSyncDone)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.syncCloudSeasonOrder()
			s.syncCloudTasks()
		}
	}
}
func (s *Service) syncCloudTasks() {
	s.mu.Lock()
	if s.requireTaskSession() != nil || s.protocols == nil {
		s.mu.Unlock()
		return
	}
	client, session := s.client, s.session
	owner := s.state.ServerURL + "\x00" + session.Agent.ID + "\x00" + s.state.InstanceID
	bindings := s.protocols.Bindings()
	states := map[string]string{}
	entries := []taskSnapshotItem{}
	for _, task := range s.tasks.Snapshot().Tasks {
		status := "pending_authorization"
		if b, ok := bindings[task.ID]; ok {
			switch {
			case b.Status == "expired":
				status = "expired"
			case b.Paused:
				status = "maintenance_paused"
			case b.Status == "alive":
				if _, ok := states[b.Protocol]; !ok {
					states[b.Protocol] = s.protocols.Status(b.Protocol).State
				}
				status = "protocol_offline"
				if states[b.Protocol] == "running" {
					status = "online"
				}
			default:
				status = "unknown"
			}
		}
		entries = append(entries, taskSnapshotItem{task.ID, status})
	}
	s.mu.Unlock()
	slices.SortFunc(entries, func(a, b taskSnapshotItem) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	hash := sha256.Sum256([]byte(owner))
	key := "season-task-sync.v1." + hex.EncodeToString(hash[:])
	raw, err := s.store.Get(key)
	if err != nil {
		return
	}
	var state taskSyncState
	if len(raw) > 0 && json.Unmarshal(raw, &state) != nil {
		return
	}
	save := func() error {
		raw, err := json.Marshal(state)
		if err != nil {
			return err
		}
		return s.store.Put(key, raw)
	}
	if state.Snapshot.Revision == 0 || !slices.Equal(entries, state.Snapshot.Tasks) {
		state.Snapshot.Revision++
		state.Snapshot.Tasks = entries
		if save() != nil {
			return
		}
	}
	if state.Sent >= state.Snapshot.Revision || time.Now().Before(state.RetryAt) {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()
	var result struct {
		Revision int64 `json:"revision"`
		Applied  bool  `json:"applied"`
	}
	err = client.Call(ctx, "PUT", "/sync/tasks", session.Token, state.Snapshot, &result)
	switch {
	case err != nil:
		state.Failures++
		state.RetryAt = time.Now().Add(syncRetryDelay(state.Failures))
	case !result.Applied && result.Revision >= state.Snapshot.Revision:
		state.Snapshot.Revision = result.Revision + 1
		state.Failures = 0
		state.RetryAt = time.Time{}
	default:
		state.Sent = state.Snapshot.Revision
		state.Failures = 0
		state.RetryAt = time.Time{}
	}
	_ = save()
}

func syncRetryDelay(failures int) time.Duration {
	delays := []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute}
	return delays[max(0, min(failures-1, len(delays)-1))]
}
