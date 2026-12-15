package tasks

import (
	"bytes"
	"robot/apps/local-agent-season/internal/store"
	"strings"
	"testing"
	"time"
)

func TestRuntimeLogsStayOutOfTaskDocument(t *testing.T) {
	root := t.TempDir()
	db, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service, err := New(root, db)
	if err != nil {
		t.Fatal(err)
	}
	task, err := service.Create()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := service.AppendRetryLog(task.ID, "retry event"); err != nil {
			t.Fatal(err)
		}
		if err := service.AppendLog(task.ID, "info", "submitting"); err != nil {
			t.Fatal(err)
		}
	}
	for range 201 {
		if err := service.AppendLog(task.ID, "debug", "temporary debug event"); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := service.Snapshot().Tasks[0]
	var retries int
	for _, entry := range snapshot.Logs {
		if entry.Text == "retry event" {
			retries++
			if entry.Count != 2 {
				t.Fatalf("repeat count: %+v", entry)
			}
		}
	}
	if retries != 1 || snapshot.Latest == nil || snapshot.Latest.Level == "debug" || len(service.DebugLogs(task.ID)) != 200 {
		t.Fatal("invalid log separation or retry aggregation")
	}
	if err := service.SaveNote(task.ID, "kept note"); err != nil {
		t.Fatal(err)
	}
	raw, err := db.Get("season-tasks.v1")
	if err != nil || bytes.Contains(raw, []byte(`"logs"`)) || bytes.Contains(raw, []byte(`"latest"`)) || bytes.Contains(raw, []byte("retry event")) {
		t.Fatalf("unexpected on-disk logs: %v", err)
	}
	reloaded, err := New(root, db)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Snapshot().Tasks[0]
	if got.Note != "kept note" || len(got.Logs) != 0 || len(reloaded.DebugLogs(task.ID)) != 0 {
		t.Fatal("unexpected data after restart")
	}
}

func TestDebugBodiesStayCompleteAndMemoryBounded(t *testing.T) {
	var buffer debugBuffer
	body := strings.Repeat("完整正文", 2000)
	buffer.add(1, body, time.Now())
	if got := buffer.byTask[1][0].Value.(debugEntry).log.Text; got != body {
		t.Fatal("debug body truncated")
	}
	large := strings.Repeat("x", maxDebugLogBytes/2+1)
	buffer.add(2, large, time.Now())
	buffer.add(3, large, time.Now())
	if buffer.bytes > maxDebugLogBytes || buffer.all.Len() != 1 {
		t.Fatal("debug memory budget not enforced")
	}
	buffer.retain(nil)
	if buffer.bytes != 0 || buffer.all.Len() != 0 {
		t.Fatal("retained debug byte count")
	}
}
