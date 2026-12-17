package notification

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"pawprint/backend/internal/pkg/apperr"
)

// Service handles notification sending logic.
type Service struct {
	repo       Repository
	smsEnabled bool
	wxEnabled  bool
	channels   ChannelConfig
}

// ChannelConfig tells whether a tenant has set up a channel's account
// (its own SMS account or WeChat official account).
type ChannelConfig interface {
	Configured(tenantID int64, kind string) bool
}

// SetChannelConfig makes SMS and WeChat sends depend on the tenant having
// configured that channel, besides the global feature flag.
func (s *Service) SetChannelConfig(c ChannelConfig) {
	s.channels = c
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo, smsEnabled: false, wxEnabled: false}
}

// SetFeatureFlags configures which channels are enabled.
func (s *Service) SetFeatureFlags(sms, wechat bool) {
	s.smsEnabled = sms
	s.wxEnabled = wechat
}

// SendRequest contains data for sending a notification.
type SendRequest struct {
	// TenantID is required: the log is written under it, the template is
	// looked up for it and the customer must belong to it.
	TenantID     int64
	StoreID      int64
	CustomerID   int64
	TemplateCode string
	Channel      string
	ScheduledAt  *time.Time
	Payload      map[string]string
}

// Send creates a notification log and dispatches based on channel.
func (s *Service) Send(req SendRequest) error {
	if req.TenantID <= 0 {
		return apperr.Internal(errors.New("notification: SendRequest.TenantID is required"))
	}
	if req.CustomerID > 0 {
		ok, err := s.repo.CustomerExists(req.TenantID, req.CustomerID)
		if err != nil {
			return apperr.Internal(err)
		}
		if !ok {
			return apperr.NotFound("客户不存在")
		}
	}

	template, err := s.repo.FindTemplate(req.TenantID, req.TemplateCode, req.Channel)
	if err != nil {
		return apperr.Internal(err)
	}

	payloadJSON := "{}"
	if req.Payload != nil {
		data, _ := json.Marshal(req.Payload)
		payloadJSON = string(data)
	}

	// Determine status based on channel availability
	status := StatusSent
	if !s.isChannelEnabled(req.TenantID, req.Channel) {
		status = StatusSkipped
	}

	// Render content if template exists
	content := ""
	if template != nil {
		content = RenderTemplate(template.Content, req.Payload)
	}

	var customerID *int64
	if req.CustomerID > 0 {
		customerID = &req.CustomerID
	}

	now := time.Now().UTC()
	log := &NotificationLog{
		TenantID:     req.TenantID,
		StoreID:      req.StoreID,
		CustomerID:   customerID,
		TemplateCode: req.TemplateCode,
		Channel:      req.Channel,
		Payload:      payloadJSON,
		Status:       status,
		SentAt:       &now,
		ScheduledAt:  req.ScheduledAt,
	}

	if err := s.repo.CreateLog(log); err != nil {
		return apperr.Internal(err)
	}

	_ = content
	return nil
}

// ScanVaccineDue is a background job over all tenants. Each due record is
// sent under its own tenant (log tenant_id and template lookup), so tenants
// are never mixed.
func (s *Service) ScanVaccineDue(now time.Time, days int) (int, error) {
	rows, err := s.repo.FindVaccineDue(now, days)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	for _, row := range rows {
		for _, channel := range []string{ChannelSMS, ChannelWechatMp} {
			if err := s.Send(SendRequest{
				TenantID:     row.TenantID,
				StoreID:      row.StoreID,
				CustomerID:   row.CustomerID,
				TemplateCode: "vaccine_due",
				Channel:      channel,
				Payload:      vaccineDuePayload(row),
			}); err != nil {
				return 0, err
			}
		}
	}
	return len(rows), nil
}

func vaccineDuePayload(row VaccineDuePet) map[string]string {
	dueAt := row.DueAt.Format("2006-01-02")
	return map[string]string{
		"petName": row.PetName,
		"dueAt":   dueAt,
		"dueDate": dueAt,
	}
}

func (s *Service) isChannelEnabled(tenantID int64, channel string) bool {
	switch channel {
	case ChannelInApp:
		return true // in-app always enabled
	case ChannelSMS:
		return s.smsEnabled && s.tenantConfigured(tenantID, "sms")
	case ChannelWechatMp:
		return s.wxEnabled && s.tenantConfigured(tenantID, "wechat_mp")
	default:
		return false
	}
}

// tenantConfigured: without a ChannelConfig (tests, old wiring) only the
// feature flags count.
func (s *Service) tenantConfigured(tenantID int64, kind string) bool {
	return s.channels == nil || s.channels.Configured(tenantID, kind)
}

// RenderTemplate replaces {placeholder} values in a template string.
func RenderTemplate(template string, payload map[string]string) string {
	result := template
	for key, value := range payload {
		result = strings.ReplaceAll(result, "{"+key+"}", value)
	}
	return result
}
