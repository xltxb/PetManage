package notification

import (
	"encoding/json"
	"errors"
	"strconv"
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
	loc        *time.Location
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

	// Determine status based on channel availability. WeChat messages are
	// queued for the Deliverer, which sends them in the background.
	status := StatusSent
	switch {
	case !s.isChannelEnabled(req.TenantID, req.Channel):
		status = StatusSkipped
	case req.Channel == ChannelWechatMp:
		status = StatusPending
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
		SentAt:       sentAt(status, now),
		ScheduledAt:  req.ScheduledAt,
	}

	if err := s.repo.CreateLog(log); err != nil {
		return apperr.Internal(err)
	}

	_ = content
	return nil
}

// scanBatch bounds one scan; what is left is sent on the next run.
const scanBatch = 500

// reminderChannels: reminders go by SMS and the official account (each
// skipped while its channel is off); the mini-program lists them either way.
var reminderChannels = []string{ChannelSMS, ChannelWechatMp}

// SetLocation sets the stores' time zone, for reminder dates and times.
func (s *Service) SetLocation(loc *time.Location) {
	s.loc = loc
}

func (s *Service) location() *time.Location {
	if s.loc != nil {
		return s.loc
	}
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("CST", 8*3600)
}

var weekdays = []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// ScanVaccineDue is a background job over all tenants: it reminds once of
// each vaccine record coming due within its store's pet.vaccine_remind_days.
// Each reminder is sent under its record's own tenant, so tenants are never
// mixed. It returns how many records it reminded of.
func (s *Service) ScanVaccineDue(now time.Time) (int, error) {
	rows, err := s.repo.FindVaccineDue(now, s.location(), scanBatch)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	for _, row := range rows {
		for _, channel := range reminderChannels {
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
		"health_record_id": strconv.FormatInt(row.RecordID, 10),
		"pet_id":           strconv.FormatInt(row.PetID, 10),
		"petName":          row.PetName,
		"vaccineName":      row.Vaccine,
		"dueAt":            dueAt,
		"dueDate":          dueAt,
	}
}

// ScanVisitReminders is a background job over all tenants: it reminds once
// of each pending appointment starting within its store's
// appointment.visit_reminder_hours. It returns how many it reminded of.
func (s *Service) ScanVisitReminders(now time.Time) (int, error) {
	rows, err := s.repo.FindVisitsDue(now, scanBatch)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	for _, row := range rows {
		for _, channel := range reminderChannels {
			if err := s.Send(SendRequest{
				TenantID:     row.TenantID,
				StoreID:      row.StoreID,
				CustomerID:   row.CustomerID,
				TemplateCode: "visit_reminder",
				Channel:      channel,
				Payload:      s.visitPayload(row),
			}); err != nil {
				return 0, err
			}
		}
	}
	return len(rows), nil
}

func (s *Service) visitPayload(row VisitDue) map[string]string {
	t := row.ScheduledStart.In(s.location())
	return map[string]string{
		"appointment_id": strconv.FormatInt(row.AppointmentID, 10),
		"start_at":       row.ScheduledStart.UTC().Format(time.RFC3339),
		"petName":        row.PetName,
		"storeName":      row.StoreName,
		"serviceName":    row.ServiceName,
		"time":           formatTime(t),
	}
}

func (s *Service) isChannelEnabled(tenantID int64, channel string) bool {
	switch channel {
	case ChannelInApp:
		return true // in-app always enabled
	case ChannelSMS:
		return s.smsEnabled && s.tenantConfigured(tenantID, "sms")
	case ChannelWechatMp:
		// Sent by the official account, or else as a mini-program
		// subscribe message: either app will do.
		return s.wxEnabled && (s.tenantConfigured(tenantID, KindWechatMp) || s.tenantConfigured(tenantID, KindWechatMini))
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

func sentAt(status string, now time.Time) *time.Time {
	if status == StatusPending {
		return nil
	}
	return &now
}
