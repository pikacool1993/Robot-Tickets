package business

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"robot/apps/local-agent-season/internal/userkey"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheckAccountRestrictionUsesLegacyProfileUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		stringGender   bool
		want           AccountRestriction
	}{
		{"string gender", `{"code":1,"data":{"black":0}}`, true, RestrictionClear},
		{"clear", `{"code":1,"data":{"black":0}}`, false, RestrictionClear},
		{"blocked", `{"code":1,"data":{"black":2}}`, false, RestrictionBlocked},
		{"missing", `{"code":1,"data":{}}`, false, RestrictionUnknown},
		{"null", `{"code":1,"data":{"black":null}}`, false, RestrictionUnknown},
		{"business failure", `{"code":2,"data":{"black":0}}`, false, RestrictionUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const keyBytes = "0123456789012345"
			key := userkey.Restore(userkey.Snapshot{Key: base64.StdEncoding.EncodeToString([]byte(keyBytes)), IV: "1234567890123456", Version: 12, Created: 1000, DeadlineUnixMilli: time.Now().Add(time.Minute).UnixMilli()})
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				call := calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Query().Get("lid2") != "321" || r.Header.Get("Authorization") != "Bearer token" {
					t.Error("incorrect member request method or session")
				}
				switch r.URL.Path {
				case "/fc/wx_api/v1/Member/getUserInfo":
					if call != 1 {
						t.Error("expected profile read first")
					}
					body := `{"code":1,"data":{"nickname":"球迷","avatar_url":"avatar","gender":1,"birthday":"2000-01-01","province":"四川省","city":"成都市","district":"青羊区","black":1}}`
					if tc.stringGender {
						body = strings.Replace(body, `"gender":1`, `"gender":"1"`, 1)
					}
					io.WriteString(w, body)
				case memberUpdatePath:
					if call != 2 {
						t.Error("expected one profile update after the read")
					}
					var req struct {
						EncryptedData string `json:"encryptedData"`
						Version       int    `json:"version"`
						ExpireTime    int64  `json:"expireTime"`
					}
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Version != 12 || req.ExpireTime/1000 != 4600 {
						t.Error("incorrect legacy update envelope", err)
					}
					raw, err := hex.DecodeString(req.EncryptedData)
					if err != nil || len(raw) == 0 || len(raw)%aes.BlockSize != 0 || req.EncryptedData != hex.EncodeToString(raw) {
						t.Error("invalid encrypted update payload")
						return
					}
					block, _ := aes.NewCipher([]byte(keyBytes))
					cipher.NewCBCDecrypter(block, []byte(key.IV)).CryptBlocks(raw, raw)
					padding := int(raw[len(raw)-1])
					const want = `{"avatar_url":"avatar","nickname":"球迷","gender":1,"birthday":"2000-01-01","province":"四川省","city":"成都市","district":"青羊区","region":["四川省","成都市","青羊区"],"code":[],"lat":"","lng":""}`
					if padding < 1 || padding > aes.BlockSize || string(raw[:len(raw)-padding]) != want {
						t.Error("profile was not sent back in the legacy format")
					}
					io.WriteString(w, tc.response)
				default:
					t.Error("unexpected member operation")
				}
			}))
			defer server.Close()
			c := NewClient()
			defer c.Close()
			c.base = server.URL
			status, err := c.CheckAccountRestriction(t.Context(), config(), Session{Token: "token", UserID: "321"}, func(_ context.Context) (userkey.Material, error) { return key, nil })
			if status != tc.want || (err != nil) != (tc.want == RestrictionUnknown) {
				t.Fatalf("restriction = %q, error = %v, want %q", status, err, tc.want)
			}
			if calls.Load() != 2 {
				t.Fatal("expected member read followed by a single update")
			}
		})
	}
}

func TestMemberGenderParsing(t *testing.T) {
	for _, raw := range []string{`1`, `"1"`, `0`, `"2"`, `null`} {
		var value memberGender
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatalf("valid %s: %v", raw, err)
		}
		encoded, _ := json.Marshal(value)
		if strings.HasPrefix(string(encoded), `"`) {
			t.Fatal("gender update must be numeric")
		}
	}
	for _, raw := range []string{`"invalid"`, `1.5`, `true`, `{}`} {
		var value memberGender
		if json.Unmarshal([]byte(raw), &value) == nil {
			t.Fatalf("invalid gender accepted %s", raw)
		}
	}
}
