package business

import (
	"context"
	"errors"
	"net/url"
)

type SeasonTierStock struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Inventory int32  `json:"inventory"`
}

func (c *Client) SeasonStock(ctx context.Context, cfg Config, session Session) ([]SeasonTierStock, error) {
	if session.Token == "" || session.UserID == "" {
		return nil, errors.New("套票库存查询需要有效业务会话")
	}
	var response struct {
		Data struct {
			Status int               `json:"status"`
			List   []SeasonTierStock `json:"list"`
		} `json:"data"`
	}
	if err := c.call(ctx, cfg, "/fc/wx_api/v1/GroupTicket/inventoryStatus?lid2="+url.QueryEscape(session.UserID), session.Token, struct{}{}, &response); err != nil {
		return nil, err
	}
	if response.Data.Status != 1 {
		return nil, nil
	}
	if response.Data.List == nil {
		return nil, errors.New("套票库存响应缺少档位列表")
	}
	return response.Data.List, nil
}
