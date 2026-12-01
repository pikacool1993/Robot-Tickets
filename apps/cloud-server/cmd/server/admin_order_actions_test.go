package main

import (
	"bytes"
	"database/sql"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAdminOrderActions(t *testing.T) {
	for _, mode := range []string{"notify", "unnotify", "delete", "unconfirmed", "missing", "audit-failure"} {
		t.Run(mode, func(t *testing.T) {
			s, mock := syncFixture(t)
			expectAdmin(mock)
			deleting := mode == "delete" || mode == "unconfirmed"
			body := `{"notified":true}`
			if mode == "unnotify" {
				body = `{"notified":false}`
			}
			if deleting {
				body = `{"confirm":true}`
			}
			if mode == "unconfirmed" {
				body = `{}`
			}
			want := 200
			if mode == "unconfirmed" {
				want = 400
			} else {
				mock.ExpectBegin()
				q := mock.ExpectQuery("SELECT id FROM agent_orders WHERE id=.*admin_deleted_at IS NULL FOR UPDATE").WithArgs(int64(8))
				if mode == "missing" {
					q.WillReturnError(sql.ErrNoRows)
					mock.ExpectRollback()
					want = 404
				} else {
					q.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(8))
					if deleting {
						mock.ExpectExec("UPDATE agent_orders SET admin_deleted_at=NOW").WithArgs(int64(8)).WillReturnResult(sqlmock.NewResult(0, 1))
					} else {
						mock.ExpectExec("UPDATE agent_orders SET admin_notified").WithArgs(mode != "unnotify", int64(8)).WillReturnResult(sqlmock.NewResult(0, 1))
					}
					audit := mock.ExpectExec("INSERT INTO audit_events")
					if mode == "audit-failure" {
						audit.WillReturnError(errors.New("write failure"))
						mock.ExpectRollback()
						want = 500
					} else {
						audit.WillReturnResult(sqlmock.NewResult(1, 1))
						mock.ExpectCommit()
					}
				}
			}
			r := httptest.NewRequest("PATCH", "/api/admin/v1/orders/8/notification", bytes.NewBufferString(body))
			r.SetPathValue("order", "8")
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			s.updateAdminOrder(w, r, deleting)
			if w.Code != want {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
		})
	}
}

func TestDeleteAllAdminOrders(t *testing.T) {
	for _, mode := range []string{"success", "empty", "unconfirmed", "unauthorized", "update-failure", "audit-failure"} {
		t.Run(mode, func(t *testing.T) {
			s, mock := syncFixture(t)
			want, body := 200, `{"confirm":true,"order_type":"match"}`
			if mode == "unauthorized" {
				mock.ExpectQuery("SELECT u.id FROM admin_sessions").WillReturnError(sql.ErrNoRows)
				want = 401
			} else {
				expectAdmin(mock)
			}
			if mode == "unconfirmed" {
				body = `{}`
				want = 400
			}
			if mode != "unauthorized" && mode != "unconfirmed" {
				mock.ExpectBegin()
				q := mock.ExpectExec("UPDATE agent_orders SET admin_deleted_at=NOW.*WHERE admin_deleted_at IS NULL AND match_id NOT LIKE 'season:%'")
				if mode == "update-failure" {
					q.WillReturnError(errors.New("update failed"))
					mock.ExpectRollback()
					want = 500
				} else {
					count := int64(12)
					if mode == "empty" {
						count = 0
					}
					q.WillReturnResult(sqlmock.NewResult(0, count))
					audit := mock.ExpectExec("INSERT INTO audit_events.*all_order_records_deleted")
					if mode == "audit-failure" {
						audit.WillReturnError(errors.New("audit failed"))
						mock.ExpectRollback()
						want = 500
					} else {
						audit.WillReturnResult(sqlmock.NewResult(1, 1))
						mock.ExpectCommit()
					}
				}
			}
			r := httptest.NewRequest("DELETE", "/api/admin/v1/orders?agent_id=ignored", bytes.NewBufferString(body))
			w := httptest.NewRecorder()
			s.deleteAllAdminOrders(w, r)
			if w.Code != want {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
			if mode == "success" && !bytes.Contains(w.Body.Bytes(), []byte(`"deleted":12`)) {
				t.Fatal("missing deletion count")
			}
		})
	}
}
