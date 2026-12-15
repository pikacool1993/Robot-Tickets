package proxyconfig

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestProfileSecretsAreHiddenAndPreservedOnEdit(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	raw := []rawProfile{{ID: 1, Name: "巨量", Provider: "juliang", ProxyType: "http", APIURL: "juliang://company/dynamic?trade_no=12345678&key=" + secret + "&mode=auth"}}
	var saved map[string]any
	m := Manager{Call: func(ctx context.Context, method, path string, body, out any) error {
		switch {
		case method == "GET" && path == "/api/proxy-profiles":
			*(out.(*[]rawProfile)) = raw
		case method == "GET" && path == "/accounts?include_members=true":
			*(out.(*[]Account)) = []Account{{Ref: "account"}}
		case method == "GET" && strings.HasPrefix(path, "/accounts/proxy"):
			id := int64(1)
			*(out.(*Setting)) = Setting{ProfileID: &id}
		case method == "PUT" && path == "/api/proxy-profiles/1":
			saved = body.(map[string]any)
		default:
			t.Fatalf("unexpected call %s %s", method, path)
		}
		return nil
	}}
	profiles, err := m.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(profiles)
	if strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), "juliang://") || profiles[0].Bound != 1 || !profiles[0].HasSecret {
		t.Fatalf("unsafe profile %s", encoded)
	}
	err = m.Save(context.Background(), Input{ID: 1, Name: "renamed", Provider: "juliang", ProxyType: "http", TradeNo: "12345678", AuthorizationMode: "auth"})
	if err != nil || saved["api_key"] != secret {
		t.Fatalf("secret not preserved: %v", err)
	}
}
func TestProxyProbeFailureDoesNotReportSuccess(t *testing.T) {
	m := Manager{Call: func(_ context.Context, method, path string, body, out any) error {
		*(out.(*TestResult)) = TestResult{Resolved: true, ProbeError: "timeout"}
		return nil
	}}
	if _, err := m.Test(context.Background(), 1, "", ""); err == nil {
		t.Fatal("probe failure reported success")
	}
}
func TestStaticProxyPasswordPreservedAndCanBeRemoved(t *testing.T) {
	var address string
	m := Manager{Call: func(_ context.Context, method, path string, body, out any) error {
		if method == "GET" {
			*(out.(*[]rawProfile)) = []rawProfile{{ID: 2, Provider: "static", APIURL: "http://user:secret@127.0.0.1:8080"}}
		} else {
			address = body.(map[string]any)["api_url"].(string)
		}
		return nil
	}}
	input := Input{ID: 2, Name: "fixed", Provider: "static", ProxyType: "http", Address: "127.0.0.1:8080", Username: "user"}
	if err := m.Save(context.Background(), input); err != nil || !strings.Contains(address, "user:secret@") {
		t.Fatalf("preserve password: %v", err)
	}
	input.Username = ""
	if err := m.Save(context.Background(), input); err != nil || strings.Contains(address, "@") {
		t.Fatalf("remove auth: %v", err)
	}
}
