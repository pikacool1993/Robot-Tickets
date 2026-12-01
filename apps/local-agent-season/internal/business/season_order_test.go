package business

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSeasonPurchaseWireContract(t *testing.T) {
	var calls []string
	response := "{\"code\":1,\"data\":9007199254740993}"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-session" || r.URL.Query().Get("lid2") != "42" {
			t.Error("invalid request authentication")
		}
		switch r.URL.Path {
		case "/fc/wx_api/v1/Open/getDefaultInfo":
			fmt.Fprint(w, "{\"code\":1,\"data\":{\"details_title\":\"公告\",\"details_text\":\"须知\",\"purchase_agreement_text\":\"协议\"}}")
		case "/fc/wx_api/v1/GroupTicket/getMemberListAndNotice":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["gid"] != "57" {
				t.Errorf("invalid tier: %v", err)
			}
			fmt.Fprint(w, `{"code":1,"data":[{"id":"1","uid":"42","realname":"本人","real_card_id":"卡1","phone":"号码1","is_self":true,"real_card_id2":"证件1","phone2":"电话1","timestamp":1700000000,"signature":"test-1","extra":"仅用于名单"},{"id":2,"uid":42,"realname":"同行","real_card_id":"卡2","phone":"号码2","is_self":false,"real_card_id2":"证件2","phone2":"电话2","timestamp":1700000001,"signature":"test-2"}]}`)
		case "/fc/wx_api/v1/GroupTicket/createGroupTicketOrder":
			q := r.URL.Query()
			if q.Get("s_time") != "1700000000" || q.Get("s_sign") != fmt.Sprintf("%x", md5.Sum([]byte("O8q0CdlR1700000000test-code42"))) {
				t.Error("invalid signature")
			}
			const expected = `{
				"cid":"57",
				"crew":[
					{"id":1,"uid":42,"realname":"本人","real_card_id":"卡1","phone":"号码1","is_self":true,"real_card_id2":"证件1","phone2":"电话1","timestamp":1700000000,"signature":"test-1","disabled":true,"disabled2":false,"showText":"必选 本人 卡1"},
					{"id":2,"uid":42,"realname":"同行","real_card_id":"卡2","phone":"号码2","is_self":false,"real_card_id2":"证件2","phone2":"电话2","timestamp":1700000001,"signature":"test-2","disabled":false,"disabled2":false,"showText":"同行 卡2"}
				],
				"form":{"province":"测试省","city":"测试市","district":"测试区","address":"测试地址","name":"收货人","phone":"测试号码","region":["测试省","测试市","测试区"]}
			}`
			var body, want any
			decoder := json.NewDecoder(r.Body)
			decoder.UseNumber()
			expectedDecoder := json.NewDecoder(strings.NewReader(expected))
			expectedDecoder.UseNumber()
			if err := expectedDecoder.Decode(&want); err != nil {
				t.Error(err)
			}
			if err := decoder.Decode(&body); err != nil || !reflect.DeepEqual(body, want) {
				t.Errorf("invalid order body: %#v, %v", body, err)
			}
			fmt.Fprint(w, response)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := NewClient()
	defer client.Close()
	client.base, client.orderBase = server.URL, server.URL
	session := Session{Token: "test-session", UserID: "42", AuthCode: "test-code"}
	cfg := config()
	info, err := client.SeasonInfo(t.Context(), cfg, session)
	if err != nil || info.Title != "公告" || info.Details != "须知" || info.Agreement != "协议" {
		t.Fatalf("invalid announcement: %+v, %v", info, err)
	}
	members, err := client.SeasonMembers(t.Context(), cfg, session, 57)
	if err != nil || len(members) != 2 {
		t.Fatalf("invalid member response: %v", err)
	}
	submit := func() (SeasonOrderResult, error) {
		return client.CreateSeasonOrder(t.Context(), cfg, session, 57, members, SeasonOrderAddress{
			Province: "测试省", City: "测试市", District: "测试区", Address: "测试地址", Name: "收货人", Phone: "测试号码",
		}, time.Unix(1700000000, 0))
	}
	result, err := submit()
	if err != nil || result.ID != "9007199254740993" {
		t.Fatalf("invalid order: %+v %v", result, err)
	}
	response = "{\"code\":2,\"msg\":\"库存不足 (error:41502)\",\"interval\":5}"
	result, err = submit()
	if err == nil || !result.StockShortage || result.RetryAfter != 5*time.Second {
		t.Fatalf("invalid shortage response: %+v %v", result, err)
	}
	want := []string{"/fc/wx_api/v1/Open/getDefaultInfo", "/fc/wx_api/v1/GroupTicket/getMemberListAndNotice", "/fc/wx_api/v1/GroupTicket/createGroupTicketOrder", "/fc/wx_api/v1/GroupTicket/createGroupTicketOrder"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("unexpected call sequence %v", calls)
	}
}
