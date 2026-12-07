package business

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"robot/apps/local-agent-season/internal/netdebug"
	"strconv"
	"strings"
	"time"
)

const seasonOrderHost = "https://fccdn5.k4n.cc"

type SeasonInfo struct {
	Title          string `json:"details_title"`
	Details        string `json:"details_text"`
	AgreementTitle string `json:"purchase_agreement_title"`
	Agreement      string `json:"purchase_agreement_text"`
}

func (c *Client) SeasonInfo(ctx context.Context, cfg Config, session Session) (SeasonInfo, error) {
	var result struct {
		Data *SeasonInfo `json:"data"`
	}
	err := c.call(ctx, cfg, "/fc/wx_api/v1/Open/getDefaultInfo?lid2="+url.QueryEscape(session.UserID), session.Token, struct{}{}, &result)
	if err != nil {
		return SeasonInfo{}, err
	}
	if result.Data == nil {
		return SeasonInfo{}, errors.New("套票公告响应缺少内容")
	}
	return *result.Data, nil
}

type SeasonMember struct {
	Person
}

func (c *Client) SeasonMembers(ctx context.Context, cfg Config, session Session, tierID int64) ([]SeasonMember, error) {
	var result struct {
		Data []SeasonMember `json:"data"`
	}
	body := map[string]string{"gid": strconv.FormatInt(tierID, 10)}
	err := c.call(ctx, cfg, "/fc/wx_api/v1/GroupTicket/getMemberListAndNotice?lid2="+url.QueryEscape(session.UserID), session.Token, body, &result)
	if err != nil {
		return nil, err
	}
	if result.Data == nil {
		return nil, errors.New("套票观演人响应缺少名单")
	}
	return result.Data, nil
}

type SeasonOrderResult struct {
	ID            string
	RetryAfter    time.Duration
	StockShortage bool
	Message       string
}

type SeasonOrderAddress struct {
	Province string   `json:"province"`
	City     string   `json:"city"`
	District string   `json:"district"`
	Address  string   `json:"address"`
	Name     string   `json:"name"`
	Phone    string   `json:"phone"`
	Region   []string `json:"region"`
}

type seasonOrderCrew struct {
	ID        uint64 `json:"id"`
	UID       uint64 `json:"uid"`
	Name      string `json:"realname"`
	Card      string `json:"real_card_id"`
	Phone     string `json:"phone"`
	Self      bool   `json:"is_self"`
	FullCard  string `json:"real_card_id2"`
	FullPhone string `json:"phone2"`
	Timestamp int64  `json:"timestamp"`
	Signature string `json:"signature"`
	Disabled  bool   `json:"disabled"`
	Disabled2 bool   `json:"disabled2"`
	ShowText  string `json:"showText"`
}

type seasonOrderBody struct {
	CID  string             `json:"cid"`
	Crew [2]seasonOrderCrew `json:"crew"`
	Form SeasonOrderAddress `json:"form"`
}

func (c *Client) CreateSeasonOrder(ctx context.Context, cfg Config, session Session, tierID int64, members []SeasonMember, address SeasonOrderAddress, at time.Time) (SeasonOrderResult, error) {
	if err := cfg.Validate(); err != nil {
		return SeasonOrderResult{}, err
	}
	if session.Token == "" || session.UserID == "" || session.AuthCode == "" || tierID <= 0 || len(members) != 2 {
		return SeasonOrderResult{}, errors.New("套票下单参数不完整")
	}
	address.Region = []string{address.Province, address.City, address.District}
	order := seasonOrderBody{CID: strconv.FormatInt(tierID, 10), Form: address}
	for i, member := range members {
		id, idErr := strconv.ParseUint(member.ID, 10, 64)
		uid, uidErr := strconv.ParseUint(member.UID, 10, 64)
		if idErr != nil || uidErr != nil || id == 0 || uid == 0 || member.Self != (i == 0) {
			return SeasonOrderResult{}, errors.New("套票观演人资料无效")
		}
		showText := member.Name + " " + member.Card
		if member.Self {
			showText = "必选 " + showText
		}
		order.Crew[i] = seasonOrderCrew{
			ID: id, UID: uid, Name: member.Name, Card: member.Card, Phone: member.Phone,
			Self: member.Self, FullCard: member.FullCard, FullPhone: member.FullPhone,
			Timestamp: member.Timestamp, Signature: member.Signature,
			Disabled: member.Self, Disabled2: false, ShowText: showText,
		}
	}
	body, err := json.Marshal(order)
	if err != nil {
		return SeasonOrderResult{}, err
	}
	seconds := strconv.FormatInt(at.Unix(), 10)
	signature := md5.Sum([]byte("O8q0CdlR" + seconds + session.AuthCode + session.UserID))
	query := url.Values{"lid2": {session.UserID}, "s_time": {seconds}, "s_sign": {hex.EncodeToString(signature[:])}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.orderBase+"/fc/wx_api/v1/GroupTicket/createGroupTicketOrder?"+query.Encode(), bytes.NewReader(body))
	if err != nil {
		return SeasonOrderResult{}, err
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	req.Header.Set("User-Agent", cfg.Template.UserAgent)
	req.Header.Set("Referer", cfg.Template.Referer)
	req.Header.Set("Authorization", "Bearer "+session.Token)
	started := time.Now()
	response, err := c.http.Do(req)
	if err != nil {
		netdebug.Response(ctx, "N5", req.Method, req.URL.Path, 0, nil, started, err)
		return SeasonOrderResult{}, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 2<<20+1))
	netdebug.Response(ctx, "N5", req.Method, req.URL.Path, response.StatusCode, raw, started, err)
	httpError := response.StatusCode < 200 || response.StatusCode >= 300
	if err != nil || len(raw) > 2<<20 {
		if httpError {
			return SeasonOrderResult{}, &APIError{HTTP: response.StatusCode}
		}
		return SeasonOrderResult{}, errors.New("套票订单响应读取失败")
	}
	var result struct {
		Code     int             `json:"code"`
		Data     json.RawMessage `json:"data"`
		Message  json.RawMessage `json:"msg"`
		Interval json.RawMessage `json:"interval"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		if httpError {
			return SeasonOrderResult{}, &APIError{HTTP: response.StatusCode}
		}
		return SeasonOrderResult{}, errors.New("套票订单响应格式错误")
	}
	var message string
	_ = json.Unmarshal(result.Message, &message)
	out := SeasonOrderResult{Message: strings.TrimSpace(message)}
	var interval int64
	if json.Unmarshal(result.Interval, &interval) == nil && interval > 0 && interval <= int64((1<<63-1)/time.Second) {
		out.RetryAfter = time.Duration(interval) * time.Second
	}
	if httpError {
		if result.Code == -1 {
			return out, &APIError{HTTP: response.StatusCode, Code: result.Code}
		}
		return out, &APIError{HTTP: response.StatusCode}
	}
	if result.Code != 1 {
		out.StockShortage = strings.Contains(out.Message, "库存不足") || strings.Contains(out.Message, "41502")
		return out, &APIError{HTTP: response.StatusCode, Code: result.Code}
	}
	out.ID, err = scalarID(result.Data)
	out.ID = strings.TrimSpace(out.ID)
	if err != nil || out.ID == "" || out.ID == "0" {
		return out, errors.New("创建成功响应缺少有效订单 ID")
	}
	return out, nil
}
