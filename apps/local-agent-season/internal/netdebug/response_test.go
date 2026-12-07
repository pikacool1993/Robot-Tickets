package netdebug

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestDebugReportsMetadataWithoutBody(t *testing.T) {
	var out bytes.Buffer
	var task string
	Configure(slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})), true)
	t.Cleanup(func() { Configure(nil, false) })
	ctx := WithTask(t.Context(), 7, func(s string) { task = s })
	Response(ctx, "N1", "POST", "/stock?token=secret-query", 200, []byte(`{"code":1,"data":"secret-body"}`), time.Now(), nil)
	if !strings.Contains(task, "HTTP 200") || !strings.Contains(task, "业务码 1") {
		t.Fatalf("missing metadata: %q", task)
	}
	if strings.Contains(task+out.String(), "secret-") {
		t.Fatal("captured query or body")
	}
	Configure(nil, true)
	task = ""
	Response(ctx, "N1", "POST", "/stock", 200, []byte(`{"code":"99999","data":[]}`), time.Now(), nil)
	if task == "" || strings.Contains(task, "99999") {
		t.Fatalf("invalid memory-only entry: %q", task)
	}
	Configure(nil, false)
	task = ""
	Response(ctx, "N1", "POST", "/stock", 200, nil, time.Now(), nil)
	if task != "" {
		t.Fatal("disabled logging emitted")
	}
}
