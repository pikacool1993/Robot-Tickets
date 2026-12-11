package taskcsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"robot/apps/local-agent-season/internal/tasks"
)

const MaxBytes = 10 << 20

var required = []string{"登记编号", "任务ID", "主观赛人", "第二观赛人", "套票类型", "收货人姓名", "收货人电话", "省份", "城市", "区/县", "详细地址"}
var bom = []byte{0xef, 0xbb, 0xbf}

type Document struct {
	header  []string
	columns map[string]int
	rows    []record
}

type record struct {
	line   int
	values []string
}

type Row struct {
	Index           int        `json:"index"`
	Line            int        `json:"line"`
	Registration    string     `json:"registration"`
	Names           [2]string  `json:"names"`
	Tiers           string     `json:"tiers"`
	Address         string     `json:"address"`
	Recipient       string     `json:"recipient"`
	Note            string     `json:"note"`
	Status          string     `json:"status"`
	Message         string     `json:"message"`
	Warning         string     `json:"warning"`
	TaskID          int64      `json:"taskId"`
	Config          tasks.Task `json:"-"`
	DefaultSelected bool       `json:"defaultSelected"`
}

type pairGroup struct {
	count, lastRow, largestRow int
	largestNumber              uint64
	hasNonNumeric              bool
}

func Parse(raw []byte) (*Document, error) {
	if len(raw) > MaxBytes {
		return nil, errors.New("CSV 文件不能超过 10 MB")
	}
	raw = bytes.TrimPrefix(raw, bom)
	if !utf8.Valid(raw) {
		return nil, errors.New("请导入 UTF-8 编码的 CSV")
	}
	reader := csv.NewReader(bytes.NewReader(raw))
	header, err := reader.Read()
	if err != nil {
		return nil, errors.New("CSV 表头无法读取")
	}
	doc := &Document{header: header, columns: make(map[string]int)}
	for index, name := range header {
		name = strings.TrimSpace(name)
		if _, exists := doc.columns[name]; exists {
			return nil, fmt.Errorf("CSV 表头重复：%s", name)
		}
		doc.columns[name] = index
	}
	for _, name := range required {
		if _, exists := doc.columns[name]; !exists {
			return nil, fmt.Errorf("缺少 CSV 列：%s", name)
		}
	}
	for {
		values, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV 格式错误：%w", err)
		}
		line, _ := reader.FieldPos(0)
		doc.rows = append(doc.rows, record{line, values})
	}
	if len(doc.rows) == 0 {
		return nil, errors.New("CSV 中没有记录")
	}
	return doc, nil
}

func (d *Document) value(r record, name string) string {
	if column, exists := d.columns[name]; exists {
		return strings.TrimSpace(r.values[column])
	}
	return ""
}

func (d *Document) Backfill(index int, taskID string) {
	d.rows[index].values[d.columns["任务ID"]] = taskID
}

func (d *Document) Export() ([]byte, error) {
	var buffer bytes.Buffer
	buffer.Write(bom)
	writer := csv.NewWriter(&buffer)
	writer.UseCRLF = true
	if err := writer.Write(d.header); err != nil {
		return nil, err
	}
	for _, row := range d.rows {
		if err := writer.Write(row.values); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buffer.Bytes(), writer.Error()
}

func (d *Document) Preview(view tasks.View, clientNumber string) []Row {
	byID := make(map[int64]tasks.Task)
	byRegistration := make(map[string]int64)
	existingPairs := make(map[[2]string]bool)
	for _, task := range view.Tasks {
		byID[task.ID] = task
		if source := task.CSVRegistration; source != nil && source.Season == view.Catalog.Season {
			byRegistration[source.Number] = task.ID
		}
		if len(task.ViewerNames) == 2 {
			existingPairs[[2]string{task.ViewerNames[0], task.ViewerNames[1]}] = true
		}
	}
	registrations := make(map[string]int)
	pairs := make(map[[2]string]pairGroup)
	for index, r := range d.rows {
		registration := d.value(r, "登记编号")
		registrations[registration]++
		pair := [2]string{d.value(r, "主观赛人"), d.value(r, "第二观赛人")}
		group := pairs[pair]
		group.count++
		group.lastRow = index
		if number, err := strconv.ParseUint(registration, 10, 64); err != nil {
			group.hasNonNumeric = true
		} else if number >= group.largestNumber {
			group.largestNumber, group.largestRow = number, index
		}
		pairs[pair] = group
	}
	rows := make([]Row, 0, len(d.rows))
	for index, r := range d.rows {
		value := func(name string) string { return d.value(r, name) }
		row := Row{Index: index, Line: r.line, Registration: value("登记编号"), Names: [2]string{value("主观赛人"), value("第二观赛人")}, Note: value("备注"), Status: "ready"}
		if taskID := value("任务ID"); taskID != "" {
			row.resolveTaskID(taskID, clientNumber, byID, byRegistration)
		} else if id := byRegistration[row.Registration]; id != 0 {
			row.Status, row.Message, row.TaskID = "linked", "登记编号已关联，跳过", id
		} else if row.Registration != "" && registrations[row.Registration] > 1 {
			row.Status, row.Message = "error", "本表登记编号重复，请核对"
		} else {
			warnings, err := row.prepare(value, view.Catalog)
			if view.ConfigError != "" {
				err = errors.New(view.ConfigError)
			}
			if err != nil {
				row.Status, row.Message = "error", err.Error()
			} else {
				if row.Names[0] == row.Names[1] {
					row.Status, row.Message = "review", "两位观赛人同名，请确认是不同成员"
				}
				group := pairs[row.Names]
				if existingPairs[row.Names] || group.count > 1 {
					if row.Status == "ready" {
						row.Status, row.Message = "duplicate", "观赛人组合重复，请确认是否仍创建"
						if group.count > 1 {
							latest := group.largestRow
							if group.hasNonNumeric {
								latest = group.lastRow
							}
							row.DefaultSelected = index == latest
							if row.DefaultSelected {
								row.Message = "本表最新登记，已默认勾选"
							}
						}
					} else {
						warnings = append(warnings, "另有记录使用同一观赛人组合")
					}
				}
			}
			row.Warning = strings.Join(warnings, "；")
		}
		row.DefaultSelected = row.DefaultSelected || row.Status == "ready"
		rows = append(rows, row)
	}
	return rows
}

func (r *Row) resolveTaskID(raw, clientNumber string, byID map[int64]tasks.Task, byRegistration map[string]int64) {
	r.Status = "error"
	if separator := strings.LastIndexByte(raw, '-'); separator >= 0 {
		if separator == 0 || raw[:separator] != clientNumber {
			r.Message = "任务 ID 的客户端编号与当前客户端不一致，请核对"
			return
		}
		raw = raw[separator+1:]
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	task, exists := byID[id]
	if err != nil || id <= 0 || !exists {
		r.Message = "任务 ID 在本机不存在，请核对"
		return
	}
	if associated := byRegistration[r.Registration]; associated != 0 && associated != id {
		r.Message = "登记编号已关联到其他任务，请核对任务 ID"
		return
	}
	if source := task.CSVRegistration; r.Registration != "" && source != nil && source.Number != r.Registration {
		r.Message = "任务 ID 对应的登记编号与本行不同，请核对"
		return
	}
	r.Status, r.Message, r.TaskID = "linked", "任务已关联，跳过", id
}
