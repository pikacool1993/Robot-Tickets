package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

func (s *Server) adminMatchDetail(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	if _, ok := s.adminKey(w, r); !ok {
		return
	}
	var in struct {
		MatchID int64 `json:"match_id"`
	}
	if !s.adminRequest(w, r, s.adminKeyID, &in) {
		return
	}
	if in.MatchID < 1 {
		s.adminFailure(w, 400, s.adminKeyID, "invalid_input", "比赛 ID 必须是正整数")
		return
	}
	base := os.Getenv("MATCH_API_BASE_URL")
	if base == "" {
		base = "https://fccdn1.k4n.cc/fc/wx_api/v1/MiniApp/getMatchInfo"
	}
	lid := os.Getenv("MATCH_API_LID2")
	bearer := os.Getenv("MATCH_API_BEARER")
	if lid == "" || bearer == "" {
		log.Printf("match detail rejected: incomplete configuration match_id=%d", in.MatchID)
		s.adminFailure(w, 503, s.adminKeyID, "match_api_unavailable", "比赛详情接口配置不完整")
		return
	}
	log.Printf("match detail request started: match_id=%d", in.MatchID)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, base, bytes.NewReader([]byte(fmt.Sprintf(`{"id":"%d"}`, in.MatchID))))
	if err != nil {
		log.Printf("match detail invalid URL configuration: match_id=%d", in.MatchID)
		s.adminFailure(w, 500, s.adminKeyID, "internal_error", "无法创建比赛详情请求")
		return
	}
	query := req.URL.Query()
	query.Set("lid2", lid)
	req.URL.RawQuery = query.Encode()
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json;charset:utf-8;")
	req.Header.Set("Referer", "https://servicewechat.com/wxffa42ecd6c0e693d/78/page-frame.html")
	req.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 26_4_2 like Mac OS X) AppleWebKit/605.1.15 MicroMessenger/8.0.71")
	client := http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		// url.Error includes the request URL, whose query contains credentials.
		var requestError *url.Error
		if errors.As(err, &requestError) {
			err = requestError.Err
		}
		log.Printf("match detail request failed: match_id=%d elapsed=%s error=%v", in.MatchID, time.Since(started), err)
		s.adminFailure(w, 502, s.adminKeyID, "match_api_unavailable", "官方比赛详情接口请求失败")
		return
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		log.Printf("match detail response read failed: match_id=%d elapsed=%s error=%v", in.MatchID, time.Since(started), err)
		s.adminFailure(w, 502, s.adminKeyID, "match_api_unavailable", "比赛详情响应读取失败")
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("match detail upstream status: match_id=%d status=%d elapsed=%s bytes=%d", in.MatchID, resp.StatusCode, time.Since(started), len(raw))
		s.adminFailure(w, 502, s.adminKeyID, "match_api_error", "官方接口返回 HTTP "+strconv.Itoa(resp.StatusCode))
		return
	}
	var detail json.RawMessage
	if err = json.Unmarshal(raw, &detail); err != nil {
		log.Printf("match detail invalid JSON response: match_id=%d elapsed=%s bytes=%d", in.MatchID, time.Since(started), len(raw))
		s.adminFailure(w, 502, s.adminKeyID, "match_api_error", "官方接口返回格式不是 JSON")
		return
	}
	log.Printf("match detail request completed: match_id=%d status=%d elapsed=%s", in.MatchID, resp.StatusCode, time.Since(started))
	s.adminRespond(w, 200, s.adminKeyID, payload{"ok", "", map[string]any{"match_id": in.MatchID, "detail": detail}})
}
