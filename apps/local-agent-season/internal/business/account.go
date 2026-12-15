package business

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"robot/apps/local-agent-season/internal/netdebug"
	"robot/apps/local-agent-season/internal/userkey"
	"strconv"
	"time"
)

type AccountRestriction string

const (
	RestrictionClear   AccountRestriction = "clear"
	RestrictionBlocked AccountRestriction = "blocked"
	RestrictionUnknown AccountRestriction = "unknown"
	memberUpdatePath                      = "/fc/wx_api/v1/Member/updateUserInfo"
)

// The member endpoint returns gender as either a JSON integer or numeric string.
// Updates retain the numeric representation required by the existing payload.
type memberGender int

func (g *memberGender) UnmarshalJSON(raw []byte) error {
	var value int
	if len(raw) > 0 && raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		parsed, err := strconv.Atoi(text)
		if err != nil {
			return errors.New("会员性别必须为整数或整数字符串")
		}
		value = parsed
	} else if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*g = memberGender(value)
	return nil
}

type memberProfile struct {
	AvatarURL string       `json:"avatar_url"`
	Nickname  string       `json:"nickname"`
	Gender    memberGender `json:"gender"`
	Birthday  string       `json:"birthday"`
	Province  string       `json:"province"`
	City      string       `json:"city"`
	District  string       `json:"district"`
}

// CheckAccountRestriction uses the same profile round trip as the legacy client.
func (c *Client) CheckAccountRestriction(ctx context.Context, cfg Config, session Session, getKey func(context.Context) (userkey.Material, error)) (AccountRestriction, error) {
	query := "?lid2=" + url.QueryEscape(session.UserID)
	var profile struct {
		Data *memberProfile `json:"data"`
	}
	err := c.call(ctx, cfg, "/fc/wx_api/v1/Member/getUserInfo"+query, session.Token, struct{}{}, &profile)
	if err != nil {
		return RestrictionUnknown, fmt.Errorf("获取会员资料：%w", err)
	}
	if profile.Data == nil {
		return RestrictionUnknown, errors.New("获取会员资料：响应缺少资料")
	}
	key, err := getKey(ctx)
	if err != nil {
		return RestrictionUnknown, fmt.Errorf("获取用户加密参数：%w", err)
	}
	if !key.Valid(time.Now()) {
		return RestrictionUnknown, errors.New("用户加密参数已过期")
	}
	raw, err := json.Marshal(struct {
		memberProfile
		Region [3]string `json:"region"`
		Code   [0]string `json:"code"`
		Lat    string    `json:"lat"`
		Lng    string    `json:"lng"`
	}{memberProfile: *profile.Data, Region: [3]string{profile.Data.Province, profile.Data.City, profile.Data.District}})
	if err != nil {
		return RestrictionUnknown, errors.New("会员资料无法序列化")
	}
	netdebug.Body(ctx, "N1", "POST", memberUpdatePath, "加密前资料", 0, raw)
	encrypted, err := key.EncryptHex(raw)
	if err != nil {
		return RestrictionUnknown, err
	}
	milliseconds, err := rand.Int(rand.Reader, big.NewInt(1000))
	if err != nil {
		return RestrictionUnknown, errors.New("会员资料请求时间生成失败")
	}
	request := struct {
		EncryptedData string `json:"encryptedData"`
		Version       int    `json:"version"`
		ExpireTime    int64  `json:"expireTime"`
	}{encrypted, key.Version, (key.Created+3600)*1000 + milliseconds.Int64()}
	var updated struct {
		Data struct {
			Black *int `json:"black"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg, memberUpdatePath+query, session.Token, request, &updated); err != nil {
		return RestrictionUnknown, fmt.Errorf("更新会员资料：%w", err)
	}
	if updated.Data.Black == nil {
		return RestrictionUnknown, errors.New("更新会员资料：响应缺少拉黑字段")
	}
	if *updated.Data.Black != 0 {
		return RestrictionBlocked, nil
	}
	return RestrictionClear, nil
}
