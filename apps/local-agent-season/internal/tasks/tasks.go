package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"robot/apps/local-agent-season/internal/business"
	"robot/apps/local-agent-season/internal/store"
)

type Tier struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Price     string `json:"price"`
	MemberNum int    `json:"member_num"`
}
type Catalog struct {
	Season int    `json:"season"`
	Tiers  []Tier `json:"tiers"`
}
type Log struct {
	retry bool
	ID    uint64 `json:"id"`
	Count int    `json:"count"`
	Level string `json:"level"`
	At    string `json:"at"`
	Text  string `json:"text"`
}
type AddressForm struct {
	Province string   `json:"province"`
	City     string   `json:"city"`
	District string   `json:"district"`
	Address  string   `json:"address"`
	Name     string   `json:"name"`
	Phone    string   `json:"phone"`
	Region   []string `json:"region"`
}
type ShippingAddress struct {
	Form AddressForm `json:"form"`
}
type Task struct {
	TierNames   []string `json:"tierNames"`
	ViewerNames []string `json:"viewerNames"`

	BusinessStatus  string       `json:"businessStatus"`
	BusinessMessage string       `json:"businessMessage"`
	People          []PersonView `json:"people"`

	AccountRestriction business.AccountRestriction `json:"accountRestriction,omitempty"`

	Note            string           `json:"note"`
	ShippingAddress *ShippingAddress `json:"shippingAddress,omitempty"`
	CSVRegistration *CSVRegistration `json:"csvRegistration,omitempty"`

	WechatNickname string `json:"wechatNickname,omitempty"`
	ProtocolAvatar string `json:"protocolAvatar,omitempty"`
	ProtocolStatus string `json:"protocolStatus,omitempty"`
	AuthProtocol   string `json:"authProtocol,omitempty"`
	Paused         bool   `json:"paused,omitempty"`
	ID             int64  `json:"id"`

	Logs   []Log `json:"logs"`
	Latest *Log  `json:"latest"`
}
type document struct {
	Business map[int64]BusinessData `json:"business,omitempty"`
	NextID   int64                  `json:"nextID"`

	Tasks []Task `json:"tasks"`
}

// MarshalJSON keeps all runtime log fields out of every task document write.
func (d document) MarshalJSON() ([]byte, error) {
	type diskDocument document
	type diskTask Task
	type taskWithoutLogs struct {
		diskTask
		Logs   *struct{} `json:"logs,omitempty"`
		Latest *struct{} `json:"latest,omitempty"`
	}
	saved := make([]taskWithoutLogs, 0, len(d.Tasks))
	for _, task := range d.Tasks {
		saved = append(saved, taskWithoutLogs{diskTask: diskTask(task)})
	}
	return json.Marshal(struct {
		diskDocument
		Tasks []taskWithoutLogs `json:"tasks"`
	}{diskDocument: diskDocument(d), Tasks: saved})
}

type View struct {
	Catalog     Catalog `json:"catalog"`
	ConfigError string  `json:"configError"`
	Tasks       []Task  `json:"tasks"`
}
type Service struct {
	debug       debugBuffer
	mu          sync.Mutex
	db          *store.Store
	doc         document
	catalog     Catalog
	configError string
}

// Service serializes task mutations, including background protocol event logs.
// The agent layer enforces the session for user operations.
func New(root string, db *store.Store) (*Service, error) {
	s := &Service{db: db, doc: document{NextID: 1, Tasks: []Task{}}, catalog: Catalog{Tiers: []Tier{}}}
	data, err := db.Get("season-tasks.v1")
	if err != nil {
		return nil, errors.New("无法读取本地任务数据")
	}
	if len(data) > 0 {
		if json.Unmarshal(data, &s.doc) != nil || s.doc.NextID < 1 {
			return nil, errors.New("本地任务数据无效")
		}
		seen := map[int64]bool{}
		for _, t := range s.doc.Tasks {
			if t.ID < 1 || t.ID >= s.doc.NextID || seen[t.ID] {
				return nil, errors.New("本地任务编号数据无效")
			}
			seen[t.ID] = true
		}
		legacy := bytes.Contains(data, []byte(`"logs":`)) || bytes.Contains(data, []byte(`"latest":`))
		for i := range s.doc.Tasks {
			task := &s.doc.Tasks[i]
			legacy = legacy || task.Logs != nil || task.Latest != nil
			task.Logs, task.Latest = nil, nil
		}
		if legacy {
			if err := s.commit(s.doc); err != nil {
				return nil, err
			}
		}
	}
	file, err := os.Open(filepath.Join(root, "config", "season-ticket-catalog.json"))
	if err != nil {
		s.configError = "无法读取套票档位配置"
		return s, nil
	}
	defer file.Close()
	data, err = io.ReadAll(io.LimitReader(file, 1024*1024+1))
	var catalog Catalog
	if err != nil || len(data) > 1024*1024 || json.Unmarshal(data, &catalog) != nil || catalog.Season < 1 || len(catalog.Tiers) == 0 {
		s.configError = "套票档位配置格式无效"
		return s, nil
	}
	seen := map[string]bool{}
	for _, tier := range catalog.Tiers {
		if tier.Name == "" || strings.TrimSpace(tier.Name) != tier.Name || seen[tier.Name] {
			s.configError = "套票档位名称为空或重复"
			return s, nil
		}
		seen[tier.Name] = true
	}
	s.catalog = catalog
	return s, nil
}

func (s *Service) clone() document {
	next := s.doc
	next.Business = cloneBusiness(s.doc.Business)
	next.Tasks = append([]Task{}, s.doc.Tasks...)
	for i := range next.Tasks {
		next.Tasks[i].TierNames = append([]string{}, next.Tasks[i].TierNames...)
		next.Tasks[i].ViewerNames = append([]string{}, next.Tasks[i].ViewerNames...)
		if a := next.Tasks[i].ShippingAddress; a != nil {
			copy := *a
			copy.Form.Region = append([]string{}, a.Form.Region...)
			next.Tasks[i].ShippingAddress = &copy
		}
		if l := next.Tasks[i].Latest; l != nil {
			copy := *l
			next.Tasks[i].Latest = &copy
		}
		next.Tasks[i].Logs = append([]Log{}, next.Tasks[i].Logs...)
	}
	return next
}
func (s *Service) commit(next document) error {
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = s.db.Put("season-tasks.v1", b); err != nil {
		return errors.New("任务保存失败，请检查软件目录权限与磁盘空间")
	}
	s.doc = next
	s.debug.retain(next.Tasks)
	return nil
}
func (s *Service) Snapshot() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := s.clone()
	tasks := copy.Tasks
	for i := range tasks {
		fillBusinessView(&tasks[i], copy.Business[tasks[i].ID])
	}
	if tasks == nil {
		tasks = []Task{}
	}
	return View{Catalog: s.catalog, ConfigError: s.configError, Tasks: tasks}
}
func (s *Service) Create() (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc.NextID >= 9007199254740991 {
		return Task{}, errors.New("任务编号已达到上限")
	}
	t := Task{ID: s.doc.NextID}
	addLog(&t, "success", "任务已创建")
	next := s.clone()
	next.NextID++
	next.Tasks = append(next.Tasks, t)
	if err := s.commit(next); err != nil {
		return Task{}, err
	}
	return t, nil
}
func (s *Service) ResetIDs() error {
	return s.ResetIDsWithSettings(nil)
}

func (s *Service) ResetIDsWithSettings(settings map[string][]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.clone()
	next.Tasks = []Task{}
	next.Business = nil
	next.NextID = 1
	if settings == nil {
		return s.commit(next)
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	settings["season-tasks.v1"] = data
	if err = s.db.PutTogether(settings); err != nil {
		return errors.New("无法保存任务编号和账号绑定")
	}
	s.doc = next
	s.debug.retain(next.Tasks)
	return nil
}

func (s *Service) Delete(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.clone()
	for i, t := range next.Tasks {
		if t.ID == id {
			next.Tasks = append(next.Tasks[:i], next.Tasks[i+1:]...)
			delete(next.Business, id)
			return s.commit(next)
		}
	}
	return errors.New("任务不存在")
}

func addLog(t *Task, level, text string) {
	addLogAt(t, level, text, time.Now())
}

func addLogAt(t *Task, level, text string, at time.Time) {
	addEvent(t, level, text, at, false)
}

func addEvent(t *Task, level, text string, at time.Time, retry bool) {
	text = strings.ToValidUTF8(text, "�")
	if len(text) > maxLogTextBytes {
		text = strings.ToValidUTF8(text[:maxLogTextBytes], "") + "…"
	}
	for i := len(t.Logs) - 1; i >= 0; i-- {
		previous := t.Logs[i]
		if retry && !previous.retry {
			if previous.Level == "error" || previous.Level == "warning" ||
				strings.Contains(previous.Text, "订单已创建") || strings.Contains(previous.Text, "任务已停止") ||
				strings.Contains(previous.Text, "任务已启动") || strings.Contains(previous.Text, "已到开售时间") {
				break
			}
			continue
		}
		prev, _ := time.Parse(time.RFC3339Nano, previous.At)
		if previous.Level == level && previous.Text == text && !at.Before(prev) && level != "success" {
			previous.Count++
			previous.At = at.Format(time.RFC3339Nano)
			copy(t.Logs[i:], t.Logs[i+1:])
			t.Logs[len(t.Logs)-1] = previous
			t.Latest = &previous
			return
		}
		break
	}
	entry := Log{retry: retry, ID: logSequence.Add(1), Count: 1, At: at.Format(time.RFC3339Nano), Level: level, Text: text}
	t.Logs = append(t.Logs, entry)
	// Deferred execution logs can arrive after synchronous UI/maintenance logs.
	// Preserve event order, retention, and the actual latest event.
	for i := len(t.Logs) - 1; i > 0; i-- {
		prev, err := time.Parse(time.RFC3339Nano, t.Logs[i-1].At)
		if err != nil || !prev.After(at) {
			break
		}
		t.Logs[i], t.Logs[i-1] = t.Logs[i-1], t.Logs[i]
	}
	if len(t.Logs) > 200 {
		copy(t.Logs, t.Logs[len(t.Logs)-200:])
		clear(t.Logs[200:])
		t.Logs = t.Logs[:200]
	}
	latest := t.Logs[len(t.Logs)-1]
	t.Latest = &latest
}
func (s *Service) AppendLog(id int64, level, text string) error {
	return s.AppendLogAt(id, level, text, time.Now())
}

// AppendLogAt keeps an event in memory using its occurrence time.
func (s *Service) AppendLogAt(id int64, level, text string, at time.Time) error {
	return s.appendEvent(id, level, text, at, false)
}

func (s *Service) AppendRetryLog(id int64, text string) error {
	return s.appendEvent(id, "warning", text, time.Now(), true)
}

func (s *Service) appendEvent(id int64, level, text string, at time.Time, retry bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.doc.Tasks {
		if s.doc.Tasks[i].ID == id {
			if level == "debug" {
				s.debug.add(id, text, at)
			} else {
				addEvent(&s.doc.Tasks[i], level, text, at, retry)
			}
			return nil
		}
	}
	return errors.New("任务不存在")
}

func normalizeNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 500 {
		return "", errors.New("任务备注不能超过 500 字")
	}
	return note, nil
}

// Notes and addresses are committed together with their non-sensitive operation log.
func (s *Service) SaveNote(id int64, note string) error {
	note, err := normalizeNote(note)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.clone()
	for i := range next.Tasks {
		if next.Tasks[i].ID == id {
			if next.Tasks[i].Note == note {
				return nil
			}
			next.Tasks[i].Note = note
			addLog(&next.Tasks[i], "success", "任务备注已更新")
			return s.commit(next)
		}
	}
	return errors.New("任务不存在")
}
func normalizeAddress(address *ShippingAddress) (*ShippingAddress, error) {
	if address == nil {
		return nil, nil
	}
	copy := *address
	f := &copy.Form
	f.Province = strings.TrimSpace(f.Province)
	f.City = strings.TrimSpace(f.City)
	f.District = strings.TrimSpace(f.District)
	f.Address = strings.TrimSpace(f.Address)
	f.Name = strings.TrimSpace(f.Name)
	f.Phone = strings.TrimSpace(f.Phone)
	for _, v := range []string{f.Province, f.City, f.District, f.Name} {
		if v == "" || len([]rune(v)) > 50 {
			return nil, errors.New("请填写完整的省、市、区县及收货人，单项不超过 50 字")
		}
	}
	if f.Address == "" || len([]rune(f.Address)) > 200 {
		return nil, errors.New("请填写详细地址，最多 200 字")
	}
	if len(f.Phone) != 11 || f.Phone[0] != '1' {
		return nil, errors.New("请填写有效的 11 位手机号")
	}
	for _, c := range f.Phone {
		if c < '0' || c > '9' {
			return nil, errors.New("手机号只能包含数字")
		}
	}
	f.Region = []string{f.Province, f.City, f.District}
	return &copy, nil
}

func (s *Service) SaveAddress(id int64, address *ShippingAddress) error {
	address, err := normalizeAddress(address)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.clone()
	for i := range next.Tasks {
		if next.Tasks[i].ID == id {
			before, _ := json.Marshal(next.Tasks[i].ShippingAddress)
			after, _ := json.Marshal(address)
			if bytes.Equal(before, after) {
				return nil
			}
			next.Tasks[i].ShippingAddress = address
			text := "收货地址已更新"
			if address == nil {
				text = "收货地址已清除"
			}
			addLog(&next.Tasks[i], "success", text)
			return s.commit(next)
		}
	}
	return errors.New("任务不存在")
}

func normalizeViewerNames(names []string) ([]string, error) {
	if len(names) != 2 {
		return nil, errors.New("请填写两位观演人的姓名")
	}
	names = []string{strings.TrimSpace(names[0]), strings.TrimSpace(names[1])}
	for _, name := range names {
		if len([]rune(name)) > 50 || strings.ContainsAny(name, "\r\n\t") {
			return nil, errors.New("观演人姓名格式无效")
		}
	}
	return names, nil
}

func (s *Service) SaveSelection(id int64, tiers, names []string) error {
	names, err := normalizeViewerNames(names)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(tiers) > 0 {
		if err := s.catalog.ValidateTiers(tiers); err != nil {
			return err
		}
	}
	next := s.clone()
	for i := range next.Tasks {
		t := &next.Tasks[i]
		if t.ID == id {
			t.TierNames = append([]string{}, tiers...)
			t.ViewerNames = names
			addLog(t, "success", "套票档位与观演人姓名已保存")
			return s.commit(next)
		}
	}
	return errors.New("任务不存在")
}

func (c Catalog) ValidateTiers(names []string) error {
	if len(names) == 0 {
		return errors.New("未选择套票档位")
	}
	allowed := map[string]bool{}
	for _, tier := range c.Tiers {
		allowed[tier.Name] = true
	}
	for _, name := range names {
		if !allowed[name] {
			return errors.New("套票档位不存在或重复，请重新选择")
		}
		delete(allowed, name)
	}
	return nil
}
