package agent

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"robot/apps/local-agent-season/internal/cloud"
	"robot/apps/local-agent-season/internal/store"
	"robot/apps/local-agent-season/internal/tasks"
)

func TestSeasonCSVPreviewCommitAndBackfill(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "config")
	if err := os.Mkdir(config, 0700); err != nil {
		t.Fatal(err)
	}
	catalog := `{"season":2026,"tiers":[{"name":"A类套票","price":"2810.00"},{"name":"E类套票","price":"1280.00"}]}`
	if err := os.WriteFile(filepath.Join(config, "season-ticket-catalog.json"), []byte(catalog), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ts, err := tasks.New(root, db)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{tasks: ts, state: State{LoggedIn: true, ClientNumber: "season-A"}, session: &cloud.Session{ExpiresAt: time.Now().Add(time.Hour)}}
	records := [][]string{
		{"备注", "登记编号", "主观赛人", "第二观赛人", "任务ID", "状态", "套票类型", "收货人姓名", "收货人电话", "省份", "城市", "区/县", "详细地址"},
		{"晚到,\n请联系", "0010", "甲", "乙", "", "表内状态", "E类套票 ￥1280, A类套票 ￥2810", "收件人", "13800000000", "四川", "成都", "新都", "示例街 1 号"},
		{"", "0002", "乙", "甲", "", "", "A类套票 ￥2810", "收件人", "13800000000", "四川省", "成都市", "新都区", "示例街 1 号"},
		{"", "0003", "丙", "丙", "", "", "E类套票 ￥1280", "收件人", "13800000000", "四川省", "成都市", "新都区", "示例街 1 号"},
		{"", "0004", "丁", "戊", "", "", "E类套票 ￥1280", "收件人", "123", "四川省", "成都市", "新都区", "示例街 2 号"},
		{"", "0005", "己", "庚", "", "", "E类套票 ￥1280", "收件人", "13800000000", "四川省", "成都市", "新都区", "示例街 3 号"},
		{"", "0006", "甲", "乙", "", "", "A类套票 ￥2810", "收件人", "13800000000", "四川省", "成都市", "新都区", "示例街 1 号"},
	}
	var input bytes.Buffer
	input.WriteString("\ufeff")
	if err := csv.NewWriter(&input).WriteAll(records); err != nil {
		t.Fatal(err)
	}
	preview, err := s.PreviewTaskCSV(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var statuses []string
	for _, row := range preview.Rows {
		statuses = append(statuses, row.Status)
	}
	if !reflect.DeepEqual(statuses, []string{"duplicate", "ready", "review", "error", "ready", "duplicate"}) {
		t.Fatalf("wrong preview statuses: %v", statuses)
	}
	first := preview.Rows[0]
	if first.Line != 2 || preview.Rows[1].Line != 4 || first.Registration != "0010" || first.Tiers != "A类套票、E类套票" ||
		!strings.HasPrefix(first.Address, "四川省 成都市 新都区") || first.Warning == "" || strings.Contains(first.Recipient, "13800000000") {
		t.Fatal("expected normalized display, masked phone and physical CSV line numbers")
	}
	if !first.DefaultSelected || !preview.Rows[1].DefaultSelected || preview.Rows[5].DefaultSelected || preview.Rows[2].DefaultSelected {
		t.Fatal("expected the highest registration number and reversed pair to be selected, with older and same-name rows unchecked")
	}
	if _, err := s.CommitTaskCSV([]int{4, 0}, nil); err == nil || len(ts.Snapshot().Tasks) != 0 {
		t.Fatal("unconfirmed row should prevent that selection from being saved")
	}
	if _, err := s.CommitTaskCSV([]int{2}, nil); err == nil {
		t.Fatal("same-name row requires confirmation")
	}
	result, err := s.CommitTaskCSV([]int{0, 4}, []int{0})
	if err != nil || result.Created != 2 || result.Rows[0].Status != "linked" || result.Rows[4].Status != "linked" {
		t.Fatalf("create failed: %v", err)
	}
	if result.Rows[5].DefaultSelected || result.Rows[1].Status != "ready" {
		t.Fatal("older registration became selected or reversed pair was flagged after import")
	}
	stored := ts.Snapshot().Tasks[0]
	if stored.ID != 1 || stored.BusinessStatus != "" || stored.CSVRegistration.Number != "0010" || stored.Note != records[1][0] ||
		!reflect.DeepEqual(stored.ViewerNames, []string{"甲", "乙"}) || !reflect.DeepEqual(stored.ShippingAddress.Form.Region, []string{"四川省", "成都市", "新都区"}) {
		t.Fatal("wrong imported configuration")
	}
	backfill, err := s.TaskCSVForExport()
	if err != nil || !bytes.HasPrefix(backfill, []byte("\ufeff")) {
		t.Fatalf("export did not produce a UTF-8 BOM CSV: %v", err)
	}
	got, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(backfill, []byte("\ufeff")))).ReadAll()
	records[1][4], records[5][4] = "season-A-1", "season-A-2"
	if err != nil || !reflect.DeepEqual(got, records) {
		t.Fatal("export changed fields other than the created rows' task IDs")
	}

	// Reopen task storage and preview the original file with blank task IDs.
	s.tasks, err = tasks.New(root, db)
	if err != nil {
		t.Fatal(err)
	}
	preview, err = s.PreviewTaskCSV(input.Bytes())
	if err != nil || preview.Rows[0].TaskID != 1 || preview.Rows[0].Status != "linked" || preview.Rows[4].TaskID != 2 || preview.Rows[4].Status != "linked" {
		t.Fatal("registration association was lost after reopening storage")
	}
	if _, err = s.CommitTaskCSV([]int{0}, []int{0}); err == nil || len(s.tasks.Snapshot().Tasks) != 2 {
		t.Fatal("reimport created a second task for a linked registration")
	}
}
