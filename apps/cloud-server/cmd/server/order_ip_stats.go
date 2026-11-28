package main

import (
	"net/http"
	"strings"
)

func (s *Server) orderIPStats(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.adminKey(w, r); !ok {
		return
	}
	q := r.URL.Query()
	where := []string{"detail_status='complete'", "simulated=FALSE", "admin_deleted_at IS NULL", "order_ip<>''", "order_ip<>'direct'"}
	args := []any{}
	for _, f := range []struct{ key, col string }{{"agent_id", "agent_id"}, {"client_number", "client_number"}, {"match_id", "match_id"}} {
		if v := strings.TrimSpace(q.Get(f.key)); v != "" {
			where = append(where, f.col+"=?")
			args = append(args, v)
		}
	}
	for _, f := range []struct{ key, op string }{{"created_from", ">="}, {"created_to", "<"}} {
		if v := strings.TrimSpace(q.Get(f.key)); v != "" {
			where = append(where, "created_at "+f.op+" ?")
			args = append(args, v+" 00:00:00")
		}
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	rows, err := s.db.QueryContext(r.Context(), "SELECT INET_NTOA(INET_ATON(order_ip) & 0xFFFFFF00), COUNT(*), COUNT(DISTINCT order_ip), MAX(created_at) FROM agent_orders"+whereSQL+" GROUP BY INET_NTOA(INET_ATON(order_ip) & 0xFFFFFF00) ORDER BY COUNT(*) DESC", args...)
	if err != nil {
		s.adminFailure(w, 500, s.adminKeyID, "internal_error", "Unable to read order IP statistics")
		return
	}
	defer rows.Close()
	type group struct {
		Segment string `json:"segment"`
		Orders  int    `json:"orders"`
		IPs     int    `json:"ips"`
		Last    string `json:"last"`
	}
	groups := []group{}
	total := 0
	for rows.Next() {
		var g group
		if err := rows.Scan(&g.Segment, &g.Orders, &g.IPs, &g.Last); err != nil {
			s.adminFailure(w, 500, s.adminKeyID, "internal_error", "Unable to read order IP statistics")
			return
		}
		total += g.Orders
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		s.adminFailure(w, 500, s.adminKeyID, "internal_error", "Unable to read order IP statistics")
		return
	}
	s.adminRespond(w, 200, s.adminKeyID, payload{"ok", "", map[string]any{"total": total, "segments": groups}})
}
