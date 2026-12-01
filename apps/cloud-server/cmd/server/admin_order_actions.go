package main

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
)

func ensureAdminOrderColumns(ctx context.Context, db *sql.DB) error {
	for _, column := range []struct{ name, definition string }{
		{"admin_notified", "BOOLEAN NOT NULL DEFAULT FALSE"},
		{"admin_deleted_at", "DATETIME(6) NULL"},
	} {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='agent_orders' AND COLUMN_NAME=?", column.name).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := db.ExecContext(ctx, "ALTER TABLE agent_orders ADD COLUMN "+column.name+" "+column.definition); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) setOrderNotification(w http.ResponseWriter, r *http.Request) {
	s.updateAdminOrder(w, r, false)
}
func (s *Server) deleteAdminOrder(w http.ResponseWriter, r *http.Request) {
	s.updateAdminOrder(w, r, true)
}

func (s *Server) deleteAllAdminOrders(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.adminKey(w, r)
	if !ok {
		return
	}
	var in struct {
		Confirm   bool   `json:"confirm"`
		OrderType string `json:"order_type"`
	}
	if !s.adminRequest(w, r, s.adminKeyID, &in) {
		return
	}
	if !in.Confirm {
		s.adminFailure(w, 400, s.adminKeyID, "confirmation_required", "请确认删除全部后台订单记录")
		return
	}
	if in.OrderType == "" {
		in.OrderType = "match"
	}
	if in.OrderType != "match" && in.OrderType != "season" {
		s.adminFailure(w, 400, s.adminKeyID, "invalid_input", "Invalid order type")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.adminFailure(w, 500, s.adminKeyID, "internal_error", "删除失败")
		return
	}
	defer tx.Rollback()
	orderFilter := "match_id NOT LIKE 'season:%'"
	if in.OrderType == "season" {
		orderFilter = "match_id LIKE 'season:%'"
	}
	result, err := tx.ExecContext(r.Context(), "UPDATE agent_orders SET admin_deleted_at=NOW(6) WHERE admin_deleted_at IS NULL AND "+orderFilter)
	var count int64
	if err == nil {
		count, err = result.RowsAffected()
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_type,actor_admin_id,event_type,source_ip,result,details) VALUES('admin',?,'all_order_records_deleted',?,'success',?)", admin, clientIP(r), jsonBytes(map[string]any{"deleted": count, "scope": in.OrderType}))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		s.adminFailure(w, 500, s.adminKeyID, "internal_error", "删除失败")
		return
	}
	s.adminRespond(w, 200, s.adminKeyID, payload{"ok", "", map[string]any{"deleted": count}})
}
func (s *Server) updateAdminOrder(w http.ResponseWriter, r *http.Request, deleting bool) {
	admin, ok := s.adminKey(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("order"), 10, 64)
	if err != nil || id < 1 {
		s.adminFailure(w, 400, s.adminKeyID, "invalid_input", "订单编号无效")
		return
	}
	var in struct {
		Notified *bool `json:"notified"`
		Confirm  bool  `json:"confirm"`
	}
	if !s.adminRequest(w, r, s.adminKeyID, &in) {
		return
	}
	if (deleting && !in.Confirm) || (!deleting && in.Notified == nil) {
		s.adminFailure(w, 400, s.adminKeyID, "invalid_input", "请确认操作内容")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		s.adminFailure(w, 500, s.adminKeyID, "internal_error", "保存失败")
		return
	}
	defer tx.Rollback()
	var exists int
	if err = tx.QueryRowContext(r.Context(), "SELECT id FROM agent_orders WHERE id=? AND admin_deleted_at IS NULL FOR UPDATE", id).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			s.adminFailure(w, 404, s.adminKeyID, "not_found", "订单记录不存在")
		} else {
			s.adminFailure(w, 500, s.adminKeyID, "internal_error", "读取失败")
		}
		return
	}
	event := "order_notification_changed"
	if deleting {
		_, err = tx.ExecContext(r.Context(), "UPDATE agent_orders SET admin_deleted_at=NOW(6) WHERE id=?", id)
		event = "order_record_deleted"
	} else {
		_, err = tx.ExecContext(r.Context(), "UPDATE agent_orders SET admin_notified=? WHERE id=?", *in.Notified, id)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_type,actor_admin_id,event_type,source_ip,result,details) VALUES('admin',?,?,?,'success',?)", admin, event, clientIP(r), jsonBytes(map[string]any{"record_id": id, "notified": in.Notified}))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		s.adminFailure(w, 500, s.adminKeyID, "internal_error", "保存失败")
		return
	}
	s.adminRespond(w, 200, s.adminKeyID, payload{"ok", "", map[string]any{"id": id, "notified": in.Notified}})
}
