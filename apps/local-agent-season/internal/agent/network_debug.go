package agent

import (
	"context"
	"sort"
	"time"

	"robot/apps/local-agent-season/internal/ippool"
	"robot/apps/local-agent-season/internal/netdebug"
	"robot/apps/local-agent-season/internal/tasks"
)

const (
	maxRuntimeDebugPerTask = 200
	maxRuntimeDebugTotal   = 5000
)

type runtimeDebugEntry struct {
	sequence uint64
	log      tasks.Log
}

type runtimeDebugRef struct {
	taskID   int64
	sequence uint64
}

func (s *Service) taskNetworkContext(ctx context.Context, id int64) context.Context {
	return netdebug.WithTask(ippool.WithTask(ctx, id), id, func(message string) {
		s.appendRuntimeDebugLog(id, message)
	})
}

func (s *Service) appendRuntimeDebugLog(taskID int64, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtimeDebug == nil {
		s.runtimeDebug = make(map[int64][]runtimeDebugEntry)
	}
	s.runtimeDebugSeq++
	entry := runtimeDebugEntry{
		sequence: s.runtimeDebugSeq,
		log:      tasks.Log{At: time.Now().Format(time.RFC3339Nano), Level: "debug", Text: message},
	}
	entries := s.runtimeDebug[taskID]
	if len(entries) >= maxRuntimeDebugPerTask {
		entries = entries[1:]
	}
	s.runtimeDebug[taskID] = append(entries, entry)
	s.runtimeDebugQ = append(s.runtimeDebugQ, runtimeDebugRef{taskID: taskID, sequence: entry.sequence})
	if len(s.runtimeDebugQ) > maxRuntimeDebugTotal {
		oldest := s.runtimeDebugQ[0]
		s.runtimeDebugQ[0] = runtimeDebugRef{}
		s.runtimeDebugQ = s.runtimeDebugQ[1:]
		kept := s.runtimeDebug[oldest.taskID]
		for i := range kept {
			if kept[i].sequence == oldest.sequence {
				kept = append(kept[:i], kept[i+1:]...)
				break
			}
		}
		if len(kept) == 0 {
			delete(s.runtimeDebug, oldest.taskID)
		} else {
			s.runtimeDebug[oldest.taskID] = kept
		}
	}
}

func (s *Service) mergeRuntimeDebugLogs(view *tasks.View) {
	existing := make(map[int64]bool, len(view.Tasks))
	for i := range view.Tasks {
		task := &view.Tasks[i]
		existing[task.ID] = true
		entries := s.runtimeDebug[task.ID]
		if len(entries) == 0 {
			continue
		}
		logs := append([]tasks.Log(nil), task.Logs...)
		for _, entry := range entries {
			logs = append(logs, entry.log)
		}
		sort.SliceStable(logs, func(i, j int) bool {
			left, leftErr := time.Parse(time.RFC3339Nano, logs[i].At)
			right, rightErr := time.Parse(time.RFC3339Nano, logs[j].At)
			if leftErr != nil || rightErr != nil {
				return logs[i].At < logs[j].At
			}
			return left.Before(right)
		})
		if len(logs) > 500 {
			logs = append([]tasks.Log(nil), logs[len(logs)-500:]...)
		}
		task.Logs = logs
		latest := logs[len(logs)-1]
		task.Latest = &latest
	}
	for id := range s.runtimeDebug {
		if !existing[id] {
			delete(s.runtimeDebug, id)
		}
	}
}
