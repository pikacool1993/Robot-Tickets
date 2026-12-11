package agent

import (
	"errors"
	"fmt"
	"strings"

	"robot/apps/local-agent-season/internal/taskcsv"
	"robot/apps/local-agent-season/internal/tasks"
)

type CSVPreview struct {
	Rows    []taskcsv.Row `json:"rows"`
	Created int           `json:"created"`
}

type csvImportState struct {
	document *taskcsv.Document
	created  int
}

func (s *Service) PreviewTaskCSV(raw []byte) (CSVPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return CSVPreview{}, err
	}
	if strings.TrimSpace(s.state.ClientNumber) == "" {
		return CSVPreview{}, errors.New("客户端编号不可用，请重新登录后导入")
	}
	view := s.tasks.Snapshot()
	if view.ConfigError != "" {
		return CSVPreview{}, errors.New(view.ConfigError)
	}
	document, err := taskcsv.Parse(raw)
	if err != nil {
		return CSVPreview{}, err
	}
	s.csvImport = &csvImportState{document: document}
	return CSVPreview{Rows: document.Preview(view, s.state.ClientNumber)}, nil
}

func (s *Service) CommitTaskCSV(indices, confirmedRows []int) (CSVPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return CSVPreview{}, err
	}
	batch := s.csvImport
	if batch == nil {
		return CSVPreview{}, errors.New("请先选择 CSV 并预览")
	}
	if len(indices) == 0 {
		return CSVPreview{}, errors.New("请选择要创建的记录")
	}
	rows := batch.document.Preview(s.tasks.Snapshot(), s.state.ClientNumber)
	confirmed := make(map[int]bool)
	for _, index := range confirmedRows {
		confirmed[index] = true
	}
	selected := make(map[int]bool)
	configs := make([]tasks.Task, 0, len(indices))
	for _, index := range indices {
		if index < 0 || index >= len(rows) || selected[index] {
			return CSVPreview{}, errors.New("导入行选择无效，请重新预览")
		}
		row := rows[index]
		if row.Status != "ready" && !((row.Status == "duplicate" || row.Status == "review") && confirmed[index]) {
			return CSVPreview{}, fmt.Errorf("CSV 第 %d 行需要核对，请重新校验或确认创建", row.Line)
		}
		selected[index] = true
		configs = append(configs, row.Config)
	}
	ids, err := s.tasks.ImportConfigured(configs)
	if err != nil {
		return CSVPreview{}, err
	}
	for i, index := range indices {
		batch.document.Backfill(index, fmt.Sprintf("%s-%d", s.state.ClientNumber, ids[i]))
	}
	batch.created += len(ids)
	return CSVPreview{Rows: batch.document.Preview(s.tasks.Snapshot(), s.state.ClientNumber), Created: batch.created}, nil
}

func (s *Service) TaskCSVForExport() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return nil, err
	}
	if s.csvImport == nil {
		return nil, errors.New("请先选择 CSV")
	}
	return s.csvImport.document.Export()
}

func (s *Service) GetTaskCSVPreview() (CSVPreview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return CSVPreview{}, err
	}
	if s.csvImport == nil {
		return CSVPreview{Rows: []taskcsv.Row{}}, nil
	}
	return CSVPreview{Rows: s.csvImport.document.Preview(s.tasks.Snapshot(), s.state.ClientNumber), Created: s.csvImport.created}, nil
}
