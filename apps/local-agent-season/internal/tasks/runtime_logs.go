package tasks

import (
	"container/list"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const maxLogTextBytes = 1024

// Evict oldest complete debug entries once the memory budget is reached.
const maxDebugLogBytes = 32 << 20

var logSequence atomic.Uint64

type debugEntry struct {
	task int64
	log  Log
}

type debugBuffer struct {
	bytes  int
	all    list.List
	byTask map[int64][]*list.Element
}

func (b *debugBuffer) add(id int64, text string, at time.Time) {
	if b.byTask == nil {
		b.byTask = make(map[int64][]*list.Element)
	}
	text = strings.ToValidUTF8(text, "�")
	for b.all.Len() > 0 && b.bytes+len(text) > maxDebugLogBytes {
		b.remove(b.all.Front())
	}
	if entries := b.byTask[id]; len(entries) == 200 {
		b.remove(entries[0])
	}
	if b.all.Len() == 5000 {
		b.remove(b.all.Front())
	}
	e := b.all.PushBack(debugEntry{id, Log{ID: logSequence.Add(1), Count: 1, At: at.Format(time.RFC3339Nano), Level: "debug", Text: text}})
	b.byTask[id] = append(b.byTask[id], e)
	b.bytes += len(text)
}

func (b *debugBuffer) remove(e *list.Element) {
	entry := e.Value.(debugEntry)
	id := entry.task
	b.bytes -= len(entry.log.Text)
	entries := b.byTask[id]
	// Both eviction paths remove the oldest entry for that task.
	entries[0] = nil
	if len(entries) == 1 {
		delete(b.byTask, id)
	} else {
		b.byTask[id] = entries[1:]
	}
	b.all.Remove(e)
}

func (b *debugBuffer) retain(tasks []Task) {
	if len(b.byTask) == 0 {
		return
	}
	ids := make(map[int64]bool, len(tasks))
	for _, t := range tasks {
		ids[t.ID] = true
	}
	for id := range b.byTask {
		if !ids[id] {
			for len(b.byTask[id]) > 0 {
				b.remove(b.byTask[id][0])
			}
		}
	}
}

func (s *Service) DebugLogs(id int64) []Log {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Log, 0, len(s.debug.byTask[id]))
	for _, e := range s.debug.byTask[id] {
		out = append(out, e.Value.(debugEntry).log)
	}
	return out
}

// RuntimeLogs is the memory-only sink for client-wide structured events.
type RuntimeLogs struct {
	mu   sync.Mutex
	task Task
}

func (r *RuntimeLogs) Write(p []byte) (int, error) {
	var entry struct {
		Time    time.Time `json:"time"`
		Level   string    `json:"level"`
		Message string    `json:"msg"`
	}
	if json.Unmarshal(p, &entry) == nil {
		r.mu.Lock()
		addLogAt(&r.task, strings.ToLower(entry.Level), entry.Message, entry.Time)
		r.mu.Unlock()
	}
	return len(p), nil
}

func (r *RuntimeLogs) Snapshot() []Log {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Log{}, r.task.Logs...)
}
