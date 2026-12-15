package netdebug

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRestrictionBodiesRequireDebugAndPreserveRawPayload(t *testing.T) {
	var lines []string
	ctx := WithBodies(WithTask(context.Background(), 1, func(s string) { lines = append(lines, s) }))
	raw := []byte("{\n  \"data\":{\"gender\":\"1\",\"key\":\"example-key\"},\"body\":\"" + strings.Repeat("完整正文", 2000) + "\"\n}")
	Configure(nil, false)
	t.Cleanup(func() { Configure(nil, false) })
	Body(ctx, "N1", "POST", "/member?lid2=id", "响应体", 200, raw)
	if len(lines) != 0 {
		t.Fatal("logged without DEBUG")
	}
	Configure(nil, true)
	Body(WithTask(context.Background(), 1, func(s string) { lines = append(lines, s) }), "N1", "POST", "/member", "响应体", 200, raw)
	if len(lines) != 0 {
		t.Fatal("logged outside scoped flow")
	}
	Body(ctx, "N1", "POST", "/member?lid2=id", "响应体", 200, raw)
	if len(lines) != 1 {
		t.Fatalf("expected single complete body, got %d", len(lines))
	}
	_, payload, ok := strings.Cut(lines[0], "\n")
	if !ok || !bytes.Equal([]byte(payload), raw) {
		t.Fatal("raw payload altered or truncated")
	}
	if strings.Contains(lines[0], "lid2=id") {
		t.Fatal("query unexpectedly logged")
	}
	lines = nil
	Body(ctx, "N1", "POST", "/member", "响应体", 502, []byte("<html>service failure</html>"))
	if !strings.HasSuffix(lines[0], "<html>service failure</html>") {
		t.Fatal("non-JSON body missing")
	}
}
