package tasks

import (
	"errors"
	"strings"
)

type CSVRegistration struct {
	Number string `json:"number"`
	Season int    `json:"season"`
}

func PrepareCSVTask(config Task, catalog Catalog) (Task, error) {
	if config.CSVRegistration == nil || strings.TrimSpace(config.CSVRegistration.Number) == "" {
		return config, errors.New("登记编号不能为空")
	}
	names, err := normalizeViewerNames(config.ViewerNames)
	if err != nil {
		return config, err
	}
	if names[0] == "" || names[1] == "" {
		return config, errors.New("主观赛人和第二观赛人均须填写")
	}
	if err := catalog.ValidateTiers(config.TierNames); err != nil {
		return config, err
	}
	if config.ShippingAddress == nil {
		return config, errors.New("请填写收货地址")
	}
	address, err := normalizeAddress(config.ShippingAddress)
	if err != nil {
		return config, err
	}
	note, err := normalizeNote(config.Note)
	if err != nil {
		return config, err
	}
	config.ViewerNames, config.ShippingAddress, config.Note = names, address, note
	config.CSVRegistration = &CSVRegistration{Number: strings.TrimSpace(config.CSVRegistration.Number), Season: catalog.Season}
	return config, nil
}

// ImportConfigured assigns IDs and commits all selected rows in one save.
func (s *Service) ImportConfigured(configs []Task) ([]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.configError != "" {
		return nil, errors.New(s.configError)
	}
	next := s.clone()
	registrations := make(map[CSVRegistration]bool)
	for _, task := range next.Tasks {
		if task.CSVRegistration != nil {
			registrations[*task.CSVRegistration] = true
		}
	}
	ids := make([]int64, 0, len(configs))
	for _, config := range configs {
		config, err := PrepareCSVTask(config, s.catalog)
		if err != nil {
			return nil, err
		}
		if registrations[*config.CSVRegistration] {
			return nil, errors.New("登记编号已关联任务，请重新校验")
		}
		if next.NextID >= 9007199254740991 {
			return nil, errors.New("任务编号已达到上限")
		}
		registrations[*config.CSVRegistration] = true
		config.ID = next.NextID
		next.NextID++
		addLog(&config, "success", "CSV 导入套票任务，等待授权")
		next.Tasks = append(next.Tasks, config)
		ids = append(ids, config.ID)
	}
	if err := s.commit(next); err != nil {
		return nil, err
	}
	return ids, nil
}
