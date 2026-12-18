package notification

import "time"

// NotificationTemplate mirrors notification_templates.
type NotificationTemplate struct {
	ID int64 `gorm:"primaryKey" json:"id"`
	// TenantID is NULL for a platform default template and set for a
	// tenant's own override of it.
	TenantID *int64 `json:"-"`
	Code     string `gorm:"size:32" json:"code"`
	Channel  string `gorm:"size:16" json:"channel"`
	Title    string `gorm:"size:128" json:"title"`
	Content  string `gorm:"type:text" json:"content"`
	Status   int16  `json:"status"`
}

func (NotificationTemplate) TableName() string { return "notification_templates" }

// NotificationLog mirrors notification_logs.
type NotificationLog struct {
	ID           int64      `gorm:"primaryKey" json:"id"`
	TenantID     int64      `json:"-"`
	StoreID      int64      `json:"store_id"`
	CustomerID   *int64     `json:"customer_id"`
	TemplateCode string     `gorm:"size:32" json:"template_code"`
	Channel      string     `gorm:"size:16" json:"channel"`
	Payload      string     `gorm:"type:jsonb" json:"payload"`
	Status       string     `gorm:"size:16;default:pending" json:"status"`
	Error        string     `gorm:"size:255" json:"error"`
	RetryCount   int16      `json:"retry_count"`
	ScheduledAt  *time.Time `json:"scheduled_at"`
	SentAt       *time.Time `json:"sent_at"`
	CreatedAt    time.Time  `json:"created_at"`
	DeliveredVia string     `gorm:"size:8" json:"delivered_via"`
}

func (NotificationLog) TableName() string { return "notification_logs" }

// VaccineDuePet is a vaccine record coming due that has not been reminded.
type VaccineDuePet struct {
	TenantID   int64
	StoreID    int64 // the customer's registration store, else the tenant's first
	CustomerID int64
	PetID      int64
	PetName    string
	RecordID   int64
	Vaccine    string // the record's title
	DueAt      time.Time
}

// VisitDue is a pending appointment starting within the store's reminder
// window that has not been reminded.
type VisitDue struct {
	TenantID       int64
	StoreID        int64
	CustomerID     int64
	AppointmentID  int64
	ScheduledStart time.Time
	PetName        string
	StoreName      string
	ServiceName    string
}

// Statuses
const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
	StatusSkipped = "skipped"
)

// Integration kinds (integration.KindWechatMini / KindWechatMp).
const (
	KindWechatMini = "wechat_mini"
	KindWechatMp   = "wechat_mp"
)

// Channels
const (
	ChannelInApp    = "inapp"
	ChannelSMS      = "sms"
	ChannelWechatMp = "wechat_mp"
)
