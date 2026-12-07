// Package netdebug records response metadata only when explicitly enabled by the desktop.
package netdebug

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"sync/atomic"
	"time"
)

type config struct {
	logger  *slog.Logger
	enabled bool
}

var current atomic.Pointer[config]

func Configure(logger *slog.Logger, enabled bool) { current.Store(&config{logger, enabled}) }

type taskKey struct{}
type taskSink struct {
	id    int64
	write func(string)
}

func WithTask(ctx context.Context, id int64, write func(string)) context.Context {
	return context.WithValue(ctx, taskKey{}, taskSink{id, write})
}

// Response never receives request headers/body or logs URL queries/signatures.
func Response(ctx context.Context, service, method, path string, status int, raw []byte, started time.Time, err error) {
	c := current.Load()
	if c == nil || !c.enabled {
		return
	}
	if u, e := url.Parse(path); e == nil {
		path = u.Path
	} else {
		path = "[invalid path]"
	}
	// Only numeric business codes are collected; a string "code" may be a login credential.
	var result struct {
		Code    json.RawMessage `json:"code"`
		Success *bool           `json:"success"`
	}
	outcome := "收到响应"
	if err != nil {
		outcome = "请求未获得完整响应"
	} else if json.Unmarshal(raw, &result) == nil {
		if len(result.Code) > 0 {
			var code int64
			if result.Code[0] != '"' && string(result.Code) != "null" && json.Unmarshal(result.Code, &code) == nil {
				outcome = fmt.Sprintf("业务码 %d", code)
			}
		} else if result.Success != nil {
			if *result.Success {
				outcome = "业务成功"
			} else {
				outcome = "业务失败"
			}
		}
	}
	task, _ := ctx.Value(taskKey{}).(taskSink)
	ms := time.Since(started).Milliseconds()
	if c.logger != nil {
		c.logger.DebugContext(ctx, "network response", "service", service, "method", method, "path", path, "task_id", task.id, "http_status", status, "elapsed_ms", ms, "result", outcome)
	}
	if task.write != nil {
		task.write(fmt.Sprintf("[DEBUG] %s %s %s HTTP %d，耗时 %dms，%s", service, method, path, status, ms, outcome))
	}
}
