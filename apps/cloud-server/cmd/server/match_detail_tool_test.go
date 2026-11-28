package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMatchDetailDiagnostics(t *testing.T) {
	for _, mode := range []string{"success", "http-error", "invalid-json", "connection-error", "missing-config", "bad-input"} {
		t.Run(mode, func(t *testing.T) {
			s, mock := syncFixture(t)
			expectAdmin(mock)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("lid2") != "secret+value" || r.URL.Query().Get("existing") != "1" {
					t.Errorf("unexpected query parameters")
				}
				if r.Header.Get("Authorization") != "Bearer private-token" {
					t.Error("missing upstream authorization")
				}
				if mode == "http-error" {
					w.WriteHeader(http.StatusForbidden)
				}
				if mode == "invalid-json" {
					_, _ = w.Write([]byte("private-token"))
					return
				}
				_, _ = w.Write([]byte(`{"data":{"id":123}}`))
			}))
			defer upstream.Close()
			t.Setenv("MATCH_API_BASE_URL", upstream.URL+"?existing=1")
			t.Setenv("MATCH_API_LID2", "secret+value")
			t.Setenv("MATCH_API_BEARER", "private-token")
			wantStatus, wantLog := 200, "request completed"
			switch mode {
			case "http-error":
				wantStatus, wantLog = 502, "status=403"
			case "invalid-json":
				wantStatus, wantLog = 502, "invalid JSON"
			case "connection-error":
				upstream.Close()
				wantStatus, wantLog = 502, "request failed"
			case "missing-config":
				t.Setenv("MATCH_API_BEARER", "")
				wantStatus, wantLog = 503, "incomplete configuration"
			case "bad-input":
				wantStatus, wantLog = 400, ""
			}
			var logs bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&logs)
			defer log.SetOutput(previous)
			body := `{"match_id":123}`
			if mode == "bad-input" {
				body = `{`
			}
			r := httptest.NewRequest("POST", "/api/admin/v1/tools/match-detail", strings.NewReader(body))
			w := httptest.NewRecorder()
			s.adminMatchDetail(w, r)
			if w.Code != wantStatus || !strings.Contains(logs.String(), wantLog) {
				t.Fatalf("status=%d logs=%s body=%s", w.Code, logs.String(), w.Body)
			}
			for _, secret := range []string{"secret+value", "secret%2Bvalue", "private-token"} {
				if strings.Contains(logs.String(), secret) {
					t.Fatal("credentials leaked into logs")
				}
			}
		})
	}
}
