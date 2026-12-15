// Account restriction body diagnostics require both ROBOT_DEBUG and an explicitly
// scoped context. Complete bodies stay in the task's memory-only debug log.
package netdebug

import (
	"context"
	"fmt"
	"net/url"
)

type bodyTraceKey struct{}

func WithBodies(ctx context.Context) context.Context {
	return context.WithValue(ctx, bodyTraceKey{}, true)
}
func Body(ctx context.Context, service, method, path, direction string, status int, raw []byte) {
	cfg := current.Load()
	if cfg == nil || !cfg.enabled {
		return
	}
	if enabled, _ := ctx.Value(bodyTraceKey{}).(bool); !enabled {
		return
	}
	task, _ := ctx.Value(taskKey{}).(taskSink)
	if task.write == nil {
		return
	}
	if u, err := url.Parse(path); err == nil {
		path = u.Path
	} else {
		path = "[无效路径]"
	}
	prefix := fmt.Sprintf("[拉黑检查] %s %s %s %s", service, method, path, direction)
	if status > 0 {
		prefix += fmt.Sprintf(" HTTP %d", status)
	}
	// Preserve original JSON types, string encoding, whitespace and non-JSON bodies.
	// A single entry prevents reverse chronological UI ordering from scrambling chunks.
	task.write(prefix + "\n" + string(raw))
}
