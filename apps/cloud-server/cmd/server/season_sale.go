package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	protocol "robot/apps/cloud-server/pkg/clientprotocol"
)

func (s *Server) readSeasonSale(ctx context.Context) (protocol.SeasonSale, error) {
	var sale protocol.SeasonSale
	var raw []byte
	err := s.db.QueryRowContext(ctx, "SELECT config FROM season_sale WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return sale, nil
	}
	if err != nil {
		return sale, err
	}
	err = json.Unmarshal(raw, &sale)
	return sale, err
}
func (s *Server) agentSeasonSale(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.agentKey(w, r); !ok {
		return
	}
	sale, err := s.readSeasonSale(r.Context())
	if err != nil {
		s.respond(w, 500, agentKeyID(), payload{"internal_error", "无法读取套票开售配置", nil})
		return
	}
	s.respond(w, 200, agentKeyID(), payload{"ok", "", protocol.SeasonSaleSnapshot{SeasonSale: sale, UnixMillis: time.Now().UnixMilli()}})
}
func (s *Server) adminSeasonSale(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.adminKey(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		sale, err := s.readSeasonSale(r.Context())
		if err != nil {
			s.businessInternal(w)
			return
		}
		s.adminRespond(w, 200, "", payload{"ok", "", sale})
		return
	}
	var sale protocol.SeasonSale
	if !s.adminRequest(w, r, "", &sale) {
		return
	}
	sale.Name = strings.TrimSpace(sale.Name)
	if sale.Name == "" || utf8.RuneCountInString(sale.Name) > 120 || sale.SaleAt.IsZero() {
		s.adminRespond(w, 400, "", payload{"invalid", "请填写套票名称和有效开售时间", nil})
		return
	}
	sale.SaleAt = sale.SaleAt.UTC()
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.businessInternal(w)
		return
	}
	defer tx.Rollback()
	raw, _ := json.Marshal(sale)
	_, err = tx.ExecContext(r.Context(), "INSERT INTO season_sale(id,config) VALUES(1,?) ON DUPLICATE KEY UPDATE config=?", raw, raw)
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_type,actor_admin_id,event_type,source_ip,result,details) VALUES('admin',?,'season_sale_updated',?,'success',?)", admin, clientIP(r), raw)
	}
	if err != nil || tx.Commit() != nil {
		s.businessInternal(w)
		return
	}
	s.adminRespond(w, 200, "", payload{"ok", "", sale})
}
