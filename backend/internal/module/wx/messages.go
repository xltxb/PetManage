package wx

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/pkg/apperr"
)

// customerMessageCodes are the notifications meant for the customer;
// others (stock_low, boarding_checkout) are for staff.
var customerMessageCodes = []string{"appointment_confirmed", "visit_reminder", "vaccine_due"}

// Built-in wording when the merchant's template is missing.
var messageDefaults = map[string][2]string{
	"appointment_confirmed": {"预约成功", "您在{storeName}的预约已确认：{serviceName} {time}"},
	"visit_reminder":        {"到店提醒", "{petName}的{serviceName}预约将于{time}开始，请准时到店。"},
	"vaccine_due":           {"疫苗到期提醒", "{petName}的{vaccineName}将于{dueDate}到期，请及时安排接种。"},
}

var weekdays = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

var leftoverPlaceholder = regexp.MustCompile(`\{[A-Za-z_]+\}`)

// renderMessage fills the template with the log's payload and the
// appointment's current details. Placeholders nothing fills are dropped
// rather than shown as "{name}".
func renderMessage(row messageRow) Message {
	vars := map[string]string{}
	var payload map[string]interface{}
	if json.Unmarshal([]byte(row.Payload), &payload) == nil {
		for k, v := range payload {
			vars[k] = fmt.Sprint(v)
		}
	}
	set := func(k, v string) {
		if v != "" {
			vars[k] = v
		}
	}
	set("storeName", row.StoreName)
	set("petName", row.PetName)
	set("serviceName", row.ServiceName)
	if row.ScheduledStart != nil {
		t := row.ScheduledStart.In(storeLoc)
		vars["time"] = fmt.Sprintf("%d月%d日 %s %s", t.Month(), t.Day(), weekdays[t.Weekday()], t.Format("15:04"))
	}
	if _, ok := vars["vaccineName"]; !ok {
		vars["vaccineName"] = "疫苗"
	}
	if _, ok := vars["dueDate"]; !ok {
		vars["dueDate"] = vars["dueAt"]
	}

	title, content := row.Title, row.Content
	def := messageDefaults[row.TemplateCode]
	if title == "" {
		title = def[0]
	}
	if content == "" {
		content = def[1]
	}
	content = notification.RenderTemplate(content, vars)
	content = strings.Join(strings.Fields(leftoverPlaceholder.ReplaceAllString(content, "")), " ")

	m := Message{
		ID: row.ID, Code: row.TemplateCode, Title: title, Content: content,
		StoreName: row.StoreName, CreatedAt: row.CreatedAt, Read: row.ReadAt != nil,
	}
	if row.AppointmentID != nil {
		m.Link = "/pages/my/my"
	}
	return m
}

// Messages pages the customer's notifications, newest first.
func (s *Service) Messages(appID string, who CustomerIdentity, page, size int) ([]Message, error) {
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return nil, err
	}
	limit, offset := pageWindow(page, size)
	rows, err := s.repo.ListMessages(tenantID, who.CustomerID, customerMessageCodes, limit, offset)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := make([]Message, len(rows))
	for i, r := range rows {
		out[i] = renderMessage(r)
	}
	return out, nil
}

// UnreadMessages counts the customer's unread notifications.
func (s *Service) UnreadMessages(appID string, who CustomerIdentity) (int64, error) {
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return 0, err
	}
	n, err := s.repo.CountUnreadMessages(tenantID, who.CustomerID, customerMessageCodes)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	return n, nil
}

// ReadMessages marks all the customer's notifications read.
func (s *Service) ReadMessages(appID string, who CustomerIdentity) error {
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return err
	}
	if err := s.repo.MarkMessagesRead(tenantID, who.CustomerID, customerMessageCodes); err != nil {
		return apperr.Internal(err)
	}
	return nil
}
