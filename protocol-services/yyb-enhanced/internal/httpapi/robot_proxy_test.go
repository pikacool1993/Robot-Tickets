package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestRobotProxyProfilesShareNativeStorageAndEnforceReferences(t *testing.T) {
	t.Setenv("ROBOT_PROTOCOL_MANAGED", "1")
	t.Setenv("ROBOT_PROTOCOL_TOKEN", "secret")
	app, e := NewApp(Config{ResourceRoot: filepath.Join(t.TempDir(), "resource"), AuthDriver: "sqlite"})
	if e != nil {
		t.Fatal(e)
	}
	defer app.Close()
	handler := app.Handler()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/robot"+path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Authorization", "Bearer secret")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	w := call("POST", "/api/proxy-profiles", `{"name":"fixed","provider":"static","proxy_type":"http","api_url":"http://user:password@127.0.0.1:8888"}`)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	profiles, e := app.db.ListProxyProviderProfiles(context.Background())
	if e != nil || len(profiles) != 1 {
		t.Fatalf("profile not in native db: %v", e)
	}
	id := profiles[0].ID
	alive := "alive"
	account, e := app.db.UpsertAccount(context.Background(), "robot-test", "buffer", nil, nil, nil, nil, nil, &alive)
	if e != nil {
		t.Fatal(e)
	}
	w = call("PUT", "/accounts/proxy", `{"ref":"robot-test","provider_profile_id":`+strconv.FormatInt(id, 10)+`,"mode":"static","protocol_proxy_mode":"account"}`)
	if w.Code != 200 {
		t.Fatalf("bind: %d %s", w.Code, w.Body.String())
	}
	saved, e := app.db.GetAccountProxySetting(context.Background(), account.ID)
	if e != nil || saved.ProviderProfileID == nil || *saved.ProviderProfileID != id {
		t.Fatalf("native setting missing: %v", e)
	}
	path := "/api/proxy-profiles/" + strconv.FormatInt(id, 10)
	if w = call(http.MethodDelete, path, ""); w.Code != 409 {
		t.Fatalf("deleted bound profile: %d", w.Code)
	}
	if w = call("GET", "/accounts", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "robot-test") {
		t.Fatalf("accounts read failed: %d", w.Code)
	}
	if w = call("PUT", "/accounts/proxy", `{"ref":"robot-test","mode":"direct"}`); w.Code != 200 {
		t.Fatalf("direct: %d %s", w.Code, w.Body.String())
	}
	if w = call(http.MethodDelete, path, ""); w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	profiles, e = app.db.ListProxyProviderProfiles(context.Background())
	if e != nil || len(profiles) != 0 {
		t.Fatalf("delete not persisted: %v", e)
	}
}
