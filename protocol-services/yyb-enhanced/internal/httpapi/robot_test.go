package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestRobotManagedRoutesPreserveBrowserAuthentication(t *testing.T) {
	t.Setenv("ROBOT_PROTOCOL_MANAGED", "1")
	t.Setenv("ROBOT_PROTOCOL_TOKEN", "managed-secret")
	t.Setenv("ROBOT_PROTOCOL_INSTANCE", "client-instance")
	app, err := NewApp(Config{ResourceRoot: filepath.Join(t.TempDir(), "resource"), AuthDriver: "sqlite"})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	alive := "alive"
	acc, err := app.db.UpsertAccount(context.Background(), "robot-openid", "buffer", nil, nil, nil, nil, nil, &alive)
	if err != nil {
		t.Fatal(err)
	}
	handler := app.Handler()
	call := func(path, token, remote string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remote
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	for _, token := range []string{"", "wrong"} {
		if w := call("/robot/health", token, "127.0.0.1:1234"); w.Code != 401 {
			t.Fatalf("unauthorized health: %d", w.Code)
		}
	}
	if w := call("/robot/health", "managed-secret", "192.0.2.10:1234"); w.Code != 401 {
		t.Fatalf("remote accepted: %d", w.Code)
	}
	if w := call("/robot/health", "managed-secret", "[::1]:1234"); w.Code != 200 || !strings.Contains(w.Body.String(), "client-instance") {
		t.Fatalf("health: %d %s", w.Code, w.Body.String())
	}
	// No credentials or proxy exist. A status read must still succeed without a refresh.
	if w := call("/robot/account?ref="+acc.OpenID, "managed-secret", "127.0.0.1:1234"); w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"alive"`) {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
	if w := call("/robot/account?ref=missing", "managed-secret", "127.0.0.1:1234"); w.Code != 404 {
		t.Fatalf("missing account: %d", w.Code)
	}
	for _, path := range []string{"/robot/qr/missing/poll", "/robot/qr/missing/confirm", "/robot/accounts/resync"} {
		method := http.MethodPost
		if strings.HasSuffix(path, "/poll") {
			method = http.MethodGet
		}
		req := httptest.NewRequest(method, path, strings.NewReader(`{"ref":"missing"}`))
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Authorization", "Bearer managed-secret")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != 404 {
			t.Fatalf("mounted route %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	if w := call("/accounts", "managed-secret", "127.0.0.1:1234"); w.Code != 401 {
		t.Fatalf("browser API bypassed: %d", w.Code)
	}
	if w := call("/", "", "127.0.0.1:1234"); w.Code != 303 {
		t.Fatalf("browser login missing: %d", w.Code)
	}
	if w := call("/robot/avatar?ref=missing&signature=wrong", "", "127.0.0.1:1234"); w.Code != 401 {
		t.Fatalf("unsigned avatar: %d", w.Code)
	}
	mac := hmac.New(sha256.New, []byte("managed-secret"))
	mac.Write([]byte("avatar:missing"))
	signature := hex.EncodeToString(mac.Sum(nil))
	if w := call("/robot/avatar?ref=missing&signature="+signature, "", "127.0.0.1:1234"); w.Code != 404 {
		t.Fatalf("signed avatar: %d", w.Code)
	}
	if w := call("/robot/health?signature="+signature, "", "127.0.0.1:1234"); w.Code != 401 {
		t.Fatalf("avatar signature used as control token: %d", w.Code)
	}
}

func TestRobotRoutesDisabledOutsideManagedProcess(t *testing.T) {
	t.Setenv("ROBOT_PROTOCOL_MANAGED", "")
	t.Setenv("ROBOT_PROTOCOL_TOKEN", "secret")
	app, err := NewApp(Config{ResourceRoot: filepath.Join(t.TempDir(), "resource")})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/robot/health", nil))
	if w.Code != 404 {
		t.Fatalf("unmanaged route exposed: %d", w.Code)
	}
}
