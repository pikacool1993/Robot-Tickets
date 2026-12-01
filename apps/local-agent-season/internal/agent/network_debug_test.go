package agent

import (
	"fmt"
	"testing"
	"time"

	"robot/apps/local-agent-season/internal/tasks"
)

func TestRuntimeDebugLogsStayInMemoryAndAreBounded(t *testing.T) {
	s := &Service{}
	for i := 0; i < maxRuntimeDebugPerTask+10; i++ {
		s.appendRuntimeDebugLog(1, fmt.Sprintf("debug %d", i))
	}
	if got := len(s.runtimeDebug[1]); got != maxRuntimeDebugPerTask {
		t.Fatalf("per-task buffer has %d entries, want %d", got, maxRuntimeDebugPerTask)
	}
	if len(s.runtimeDebugQ) > maxRuntimeDebugTotal {
		t.Fatalf("global queue has %d entries, limit is %d", len(s.runtimeDebugQ), maxRuntimeDebugTotal)
	}

	persistent := tasks.Log{At: time.Now().Add(-time.Minute).Format(time.RFC3339Nano), Level: "info", Text: "persistent task log"}
	view := tasks.View{Tasks: []tasks.Task{{ID: 1, Logs: []tasks.Log{persistent}}}}
	s.mergeRuntimeDebugLogs(&view)
	if got := len(view.Tasks[0].Logs); got != maxRuntimeDebugPerTask+1 {
		t.Fatalf("merged view has %d entries", got)
	}
	if view.Tasks[0].Latest == nil || view.Tasks[0].Latest.Level != "debug" {
		t.Fatal("latest task log does not include runtime debug entry")
	}
	for i := int64(2); i < int64(maxRuntimeDebugTotal+3); i++ {
		s.appendRuntimeDebugLog(i, "bounded globally")
	}
	if got := len(s.runtimeDebugQ); got != maxRuntimeDebugTotal {
		t.Fatalf("global queue has %d entries, want %d", got, maxRuntimeDebugTotal)
	}
}
