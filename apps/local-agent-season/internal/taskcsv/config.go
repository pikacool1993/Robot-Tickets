package taskcsv

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"robot/apps/local-agent-season/internal/tasks"
)

func (r *Row) prepare(value func(string) string, catalog tasks.Catalog) ([]string, error) {
	if r.Registration == "" {
		return nil, errors.New("登记编号不能为空")
	}
	for _, field := range required[2:] {
		if value(field) == "" {
			return nil, fmt.Errorf("%s不能为空", field)
		}
	}
	tiers, warnings, err := parseTiers(value("套票类型"), catalog)
	if err != nil {
		return warnings, err
	}
	r.Tiers = strings.Join(tiers, "、")
	province, city, district := value("省份"), value("城市"), value("区/县")
	province, city, district = normalizeRegion(province, city, district)
	if province != value("省份") || city != value("城市") || district != value("区/县") {
		warnings = append(warnings, "已标准化省市区写法")
	}
	r.Address = strings.Join([]string{province, city, district, value("详细地址")}, " ")
	r.Recipient = value("收货人姓名")
	config, err := tasks.PrepareCSVTask(tasks.Task{
		CSVRegistration: &tasks.CSVRegistration{Number: r.Registration},
		TierNames:       tiers,
		ViewerNames:     r.Names[:],
		Note:            r.Note,
		ShippingAddress: &tasks.ShippingAddress{Form: tasks.AddressForm{
			Name: value("收货人姓名"), Phone: value("收货人电话"),
			Province: province, City: city, District: district, Address: value("详细地址"),
		}},
	}, catalog)
	if err != nil {
		return warnings, err
	}
	phone := config.ShippingAddress.Form.Phone
	r.Recipient += " · " + phone[:3] + "****" + phone[7:]
	r.Config = config
	return warnings, nil
}

func parseTiers(raw string, catalog tasks.Catalog) ([]string, []string, error) {
	options := strings.Split(strings.ReplaceAll(raw, "，", ","), ",")
	selected := make(map[string]bool)
	var warnings []string
	for _, rawOption := range options {
		label := strings.TrimSpace(rawOption)
		if label == "" {
			return nil, warnings, errors.New("套票类型含空选项")
		}
		name, price := label, ""
		if i := strings.IndexAny(label, "￥¥"); i >= 0 {
			name = strings.TrimSpace(label[:i])
			price = strings.TrimSpace(strings.TrimLeft(label[i:], "￥¥"))
			if _, err := strconv.ParseFloat(price, 64); err != nil {
				return nil, warnings, errors.New("套票类型中的标价无效")
			}
		}
		matched := false
		for _, tier := range catalog.Tiers {
			code := strings.TrimSuffix(tier.Name, "类套票")
			if name != tier.Name && !(code != tier.Name && (strings.EqualFold(name, code) || strings.EqualFold(name, code+"类"))) {
				continue
			}
			selected[tier.Name], matched = true, true
			if price != "" {
				listed, _ := strconv.ParseFloat(price, 64)
				current, err := strconv.ParseFloat(tier.Price, 64)
				if err == nil && listed != current {
					warnings = append(warnings, tier.Name+"标价与本机目录不同，使用本机目录")
				}
			}
			break
		}
		if !matched {
			return nil, warnings, fmt.Errorf("本机套票目录无此档位：%s", name)
		}
	}
	var tiers []string
	for _, tier := range catalog.Tiers {
		if selected[tier.Name] {
			tiers = append(tiers, tier.Name)
		}
	}
	return tiers, warnings, nil
}

// Standardize known aliases only in their province/city context.
func normalizeRegion(province, city, district string) (string, string, string) {
	switch province {
	case "四川", "四川省":
		province = "四川省"
		switch city {
		case "成都", "德阳", "遂宁", "眉山":
			city += "市"
		}
		if city == "成都市" && district == "新都" {
			district = "新都区"
		}
	case "重庆", "重庆市":
		province = "重庆市"
		if city == "重庆" {
			city = "重庆市"
		}
	}
	return province, city, district
}
