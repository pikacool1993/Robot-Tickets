package tasks

import (
	"encoding/json"
	"errors"
	"robot/apps/local-agent-season/internal/business"
	"strings"
)

type BusinessData struct {
	DeviceID   string            `json:"deviceId"`
	DeviceType string            `json:"deviceType"`
	Account    string            `json:"account"`
	People     []business.Person `json:"people"`
	Status     string            `json:"status"`
	Message    string            `json:"message"`

	AccountRestriction business.AccountRestriction `json:"accountRestriction,omitempty"`
}
type PersonView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Card  string `json:"card"`
	Phone string `json:"phone"`
	Self  bool   `json:"self"`
}

func cloneBusiness(in map[int64]BusinessData) map[int64]BusinessData {
	out := map[int64]BusinessData{}
	raw, _ := json.Marshal(in)
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[int64]BusinessData{}
	}
	return out
}
func fillBusinessView(t *Task, b BusinessData) {
	t.BusinessStatus = b.Status
	t.BusinessMessage = b.Message
	t.AccountRestriction = b.AccountRestriction
	t.People = []PersonView{}
	for _, p := range b.People {
		t.People = append(t.People, PersonView{p.ID, p.Name, maskPersonValue(p.Card), maskPersonValue(p.Phone), p.Self})
	}
}

func (s *Service) Business(id int64) (BusinessData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.doc.Tasks {
		if t.ID == id {
			return cloneBusiness(s.doc.Business)[id], nil
		}
	}
	return BusinessData{}, errors.New("任务不存在")
}
func (s *Service) SaveBusiness(id int64, b BusinessData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.clone()
	for _, t := range next.Tasks {
		if t.ID == id {
			next.Business[id] = b
			return s.commit(next)
		}
	}
	return errors.New("任务不存在")
}
func (s *Service) SaveAccountRestriction(id int64, account string, restriction business.AccountRestriction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.doc.Business[id]
	if !ok || b.Account != account {
		return errors.New("任务账号已变化")
	}
	if b.AccountRestriction == restriction {
		return nil
	}
	next := s.clone()
	b = next.Business[id]
	b.AccountRestriction = restriction
	next.Business[id] = b
	return s.commit(next)
}

func (s *Service) DisableBusiness() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.clone()
	for id, b := range next.Business {
		b.Status = "waiting"
		b.Message = "等待协议账号检查与业务登录"
		next.Business[id] = b
	}
	return s.commit(next)
}

func (s *Service) EnsureBusinessDeviceID(id int64, device string) (string, error) {
	if device != "windows" && device != "android" && device != "ios" {
		return "", errors.New("设备类型无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.clone()
	for _, t := range next.Tasks {
		if t.ID == id {
			b := next.Business[id]
			if b.DeviceID != "" && b.DeviceType == device {
				return b.DeviceID, nil
			}
			generated, err := business.NewDeviceID()
			if err != nil {
				return "", err
			}
			b.DeviceID = generated
			b.DeviceType = device
			next.Business[id] = b
			if err = s.commit(next); err != nil {
				return "", err
			}
			return generated, nil
		}
	}
	return "", errors.New("任务不存在")
}

func maskPersonValue(value string) string {
	if value == "" || strings.Contains(value, "*") {
		return value
	}
	chars := []rune(value)
	if len(chars) <= 7 {
		return "***"
	}
	return string(chars[:3]) + "****" + string(chars[len(chars)-4:])
}
