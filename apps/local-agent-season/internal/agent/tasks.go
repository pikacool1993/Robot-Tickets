package agent

import (
	"context"
	"errors"
	"robot/apps/local-agent-season/internal/tasks"
	"time"
)

func (s *Service) requireTaskSession() error {
	if s.ctx != nil && s.ctx.Err() != nil {
		return errors.New("客户端正在退出")
	}
	if s.session == nil || !s.state.LoggedIn || !time.Now().Before(s.session.ExpiresAt) {
		return errors.New("请先登录客户端")
	}
	return nil
}

func (s *Service) TaskPersonDetails(id int64, personID string) (tasks.PersonView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return tasks.PersonView{}, err
	}
	data, err := s.tasks.Business(id)
	if err != nil {
		return tasks.PersonView{}, err
	}
	if s.protocols == nil {
		return tasks.PersonView{}, errors.New("请先绑定微信账号")
	}
	binding, ok := s.protocols.Bindings()[id]
	if !ok || binding.Protocol != s.state.AuthProtocol || binding.Status != "alive" || binding.Paused ||
		data.Account != binding.Protocol+":"+binding.Account.Ref {
		return tasks.PersonView{}, errors.New("账号状态已变化，请刷新观演人")
	}
	for _, person := range data.People {
		if person.ID == personID {
			card, phone := person.FullCard, person.FullPhone
			if card == "" {
				card = person.Card
			}
			if phone == "" {
				phone = person.Phone
			}
			return tasks.PersonView{ID: person.ID, Name: person.Name, Card: card, Phone: phone, Self: person.Self}, nil
		}
	}
	return tasks.PersonView{}, errors.New("观演人不存在，请刷新名单")
}

func (s *Service) TaskView() (SeasonView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return SeasonView{}, err
	}
	now := time.Now()
	s.advanceSeasonLocked(now)
	runs := make(map[int64]seasonRun, len(s.saleRuns))
	for id, r := range s.saleRuns {
		runs[id] = r
	}
	view := s.taskViewLocked()
	return SeasonView{View: view, Sale: s.seasonSaleAtLocked(now), Runs: runs, AutoRefresh: s.autoRefresh, OrderDelay: s.orderDelay}, nil
}
func (s *Service) taskViewLocked() tasks.View {
	view := s.tasks.Snapshot()
	if s.protocols != nil {
		bindings := s.protocols.Bindings()
		for i := range view.Tasks {
			if b, ok := bindings[view.Tasks[i].ID]; ok && b.Protocol == s.state.AuthProtocol {
				view.Tasks[i].WechatNickname = b.Account.Nickname
				view.Tasks[i].ProtocolAvatar = b.Account.Avatar
				view.Tasks[i].ProtocolStatus = b.Status
				view.Tasks[i].AuthProtocol = b.Protocol
				view.Tasks[i].Paused = b.Paused
				cached, _ := s.tasks.Business(view.Tasks[i].ID)
				sameAccount := cached.Account == b.Protocol+":"+b.Account.Ref
				if !sameAccount {
					view.Tasks[i].AccountRestriction = ""
				}
				if b.Status != "alive" || b.Paused || !sameAccount {
					view.Tasks[i].People = nil
					view.Tasks[i].BusinessStatus = "waiting"
					view.Tasks[i].BusinessMessage = "等待业务登录"
				}

				if b.Protocol == "yyb" && b.Account.Ref != "" {
					view.Tasks[i].ProtocolAvatar = s.protocols.AvatarURL(b.Protocol, b.Account)
				}
			} else {
				view.Tasks[i].People = nil
				view.Tasks[i].BusinessStatus = ""
				view.Tasks[i].BusinessMessage = ""
				view.Tasks[i].AccountRestriction = ""
			}
		}
	}
	return view
}
func (s *Service) CreateTask() (tasks.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return tasks.Task{}, err
	}
	return s.tasks.Create()
}
func (s *Service) DeleteTask(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	if err := s.requireSeasonStoppedLocked(id); err != nil {
		return err
	}

	if s.protocols != nil {
		ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
		defer cancel()
		if err := s.protocols.DeleteTask(ctx, id); err != nil {
			if logErr := s.tasks.AppendLog(id, "error", "删除任务失败：协议账号退出未确认，请启动所属协议后重试"); logErr != nil {
				s.log.Warn("task log persistence failed")
			}
			return err
		}
	}
	s.stopTaskBusinessLocked(id)
	if err := s.tasks.Delete(id); err != nil {
		return err
	}
	delete(s.saleRuns, id)
	if s.ipPool != nil {
		s.ipPool.Release(id)
	}
	return nil
}

func (s *Service) SaveTaskNote(id int64, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	return s.tasks.SaveNote(id, note)
}
func (s *Service) SaveTaskAddress(id int64, address *tasks.ShippingAddress) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return err
	}
	if err := s.requireSeasonStoppedLocked(id); err != nil {
		return err
	}
	return s.tasks.SaveAddress(id, address)
}

func (s *Service) TaskDebugLogs(id int64) ([]tasks.Log, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.requireTaskSession(); err != nil {
		return nil, err
	}
	return s.tasks.DebugLogs(id), nil
}
