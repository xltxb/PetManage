// Package integration keeps each tenant's third-party credentials: its own
// WeChat mini-program, WeChat official account and SMS account. Secrets are
// stored encrypted and never returned by the API.
package integration

import "time"

// Kinds of integration.
const (
	KindWechatMini = "wechat_mini" // app_id = AppID, secret = AppSecret
	KindWechatMp   = "wechat_mp"   // app_id = AppID, secret = AppSecret
	KindSMS        = "sms"         // app_id = AccessKey ID, secret = AccessKey secret
)

// Kinds lists every kind, in display order.
var Kinds = []string{KindWechatMini, KindWechatMp, KindSMS}

func validKind(kind string) bool {
	for _, k := range Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// Integration mirrors the tenant_integrations table.
type Integration struct {
	TenantID  int64   `gorm:"primaryKey"`
	Kind      string  `gorm:"primaryKey;size:16"`
	AppID     *string `gorm:"size:64"`
	SecretEnc []byte
	Extra     string `gorm:"type:jsonb;default:'{}'"`
	UpdatedAt time.Time
}

func (Integration) TableName() string { return "tenant_integrations" }

// View is what the API shows: never the secret, only whether one is set.
type View struct {
	Kind      string            `json:"kind"`
	AppID     string            `json:"app_id"`
	SecretSet bool              `json:"secret_set"`
	Extra     map[string]string `json:"extra"`
	UpdatedAt *time.Time        `json:"updated_at"`
}

// SaveRequest is the PUT /integrations/:kind body. A missing or empty
// secret keeps the stored one.
type SaveRequest struct {
	AppID  string            `json:"app_id"`
	Secret string            `json:"secret"`
	Extra  map[string]string `json:"extra"`
}
