package notification

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// Repository defines the data access interface for notifications.
type Repository interface {
	CreateLog(log *NotificationLog) error
	// FindTemplate returns the tenant's own active template for code/channel
	// if it has one, else the active platform default (tenant_id IS NULL),
	// else nil.
	FindTemplate(tenantID int64, code, channel string) (*NotificationTemplate, error)
	// CustomerExists reports whether the customer exists in the tenant.
	CustomerExists(tenantID, customerID int64) (bool, error)
	// FindPendingLogs is a cross-tenant background query; every returned log
	// carries its own TenantID and must be processed under that tenant.
	FindPendingLogs(limit int) ([]NotificationLog, error)
	// FindVaccineDue is a cross-tenant background query: vaccine records
	// due from today (in loc) within each store's pet.vaccine_remind_days,
	// not yet reminded. Every row carries the TenantID of its pet.
	FindVaccineDue(now time.Time, loc *time.Location, limit int) ([]VaccineDuePet, error)
	// FindVisitsDue is a cross-tenant background query: pending
	// appointments starting within each store's
	// appointment.visit_reminder_hours, not yet reminded.
	FindVisitsDue(now time.Time, limit int) ([]VisitDue, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

// CreateLog inserts a log; log.TenantID must already be set by the caller.
func (r *repo) CreateLog(log *NotificationLog) error {
	return r.db.Create(log).Error
}

func (r *repo) FindTemplate(tenantID int64, code, channel string) (*NotificationTemplate, error) {
	// Find, not First: a missing template is normal (the platform has none
	// for some code/channel pairs) and must not be logged as an error.
	var found []NotificationTemplate
	err := r.db.Where("code = ? AND channel = ? AND status = 1 AND (tenant_id = ? OR tenant_id IS NULL)", code, channel, tenantID).
		Order("tenant_id NULLS LAST").Limit(1).Find(&found).Error
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

func (r *repo) CustomerExists(tenantID, customerID int64) (bool, error) {
	var count int64
	err := r.db.Table("customers").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", customerID, tenantID).
		Count(&count).Error
	return count > 0, err
}

func (r *repo) FindPendingLogs(limit int) ([]NotificationLog, error) {
	var logs []NotificationLog
	err := r.db.Where("status = ? AND retry_count < 3", StatusPending).
		Order("created_at ASC").Limit(limit).Find(&logs).Error
	return logs, err
}

// settingInt reads an integer setting of a store, else of its tenant,
// else def. tenant and store are SQL expressions of the outer query.
func settingInt(tenant, store, key string, def int) string {
	one := func(scope string) string {
		return `(SELECT CASE WHEN (ss.value #>> '{}') ~ '^[0-9]{1,4}$' THEN (ss.value #>> '{}')::int END
			FROM system_settings ss WHERE ss.tenant_id = ` + tenant + ` AND ` + scope + ` AND ss.key = '` + key + `' LIMIT 1)`
	}
	return fmt.Sprintf("COALESCE(%s, %s, %d)", one("ss.store_id = "+store), one("ss.store_id IS NULL"), def)
}

// notReminded: no log of the template for the customer carries this id.
func notReminded(template, payloadKey, idExpr, tenant, customer string) string {
	return `NOT EXISTS (SELECT 1 FROM notification_logs nl
		WHERE nl.tenant_id = ` + tenant + ` AND nl.customer_id = ` + customer + `
			AND nl.template_code = '` + template + `' AND nl.payload->>'` + payloadKey + `' = (` + idExpr + `)::text)`
}

func (r *repo) FindVaccineDue(now time.Time, loc *time.Location, limit int) ([]VaccineDuePet, error) {
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	var rows []VaccineDuePet
	err := r.db.Raw(`SELECT x.* FROM (
			SELECT phr.tenant_id, COALESCE(c.register_store_id,
					(SELECT min(st.id) FROM stores st WHERE st.tenant_id = phr.tenant_id)) AS store_id,
				p.customer_id, p.id AS pet_id, p.name AS pet_name,
				phr.id AS record_id, phr.title AS vaccine, phr.next_due_at AS due_at
			FROM pet_health_records phr
			JOIN pets p ON p.id = phr.pet_id AND p.tenant_id = phr.tenant_id AND p.deleted_at IS NULL AND p.status = 1
			JOIN customers c ON c.id = p.customer_id AND c.tenant_id = p.tenant_id AND c.deleted_at IS NULL
			JOIN tenants t ON t.id = phr.tenant_id AND t.status = 1 AND t.deleted_at IS NULL
			WHERE phr.type = 'vaccine' AND phr.next_due_at >= ?::date
				AND `+notReminded("vaccine_due", "health_record_id", "phr.id", "phr.tenant_id", "p.customer_id")+`
		) x
		WHERE x.store_id IS NOT NULL
			AND x.due_at < ?::date + `+settingInt("x.tenant_id", "x.store_id", "pet.vaccine_remind_days", 7)+`
		ORDER BY x.tenant_id, x.record_id LIMIT ?`, today, today, limit).Scan(&rows).Error
	return rows, err
}

func (r *repo) FindVisitsDue(now time.Time, limit int) ([]VisitDue, error) {
	var rows []VisitDue
	err := r.db.Raw(`SELECT a.tenant_id, a.store_id, a.customer_id, a.id AS appointment_id, a.scheduled_start,
			COALESCE(p.name, '') AS pet_name, s.name AS store_name,
			COALESCE((SELECT string_agg(ai.service_name, '、' ORDER BY ai.id) FROM appointment_items ai
				WHERE ai.tenant_id = a.tenant_id AND ai.appointment_id = a.id), '') AS service_name
		FROM appointments a
		JOIN customers c ON c.id = a.customer_id AND c.tenant_id = a.tenant_id AND c.deleted_at IS NULL
		JOIN stores s ON s.id = a.store_id AND s.tenant_id = a.tenant_id AND s.deleted_at IS NULL
		JOIN tenants t ON t.id = a.tenant_id AND t.status = 1 AND t.deleted_at IS NULL
		LEFT JOIN pets p ON p.id = a.pet_id AND p.tenant_id = a.tenant_id
		WHERE a.status = 'pending' AND a.deleted_at IS NULL AND a.scheduled_start > ?
			AND a.scheduled_start <= ?::timestamptz + make_interval(hours => `+settingInt("a.tenant_id", "a.store_id", "appointment.visit_reminder_hours", 24)+`)
			AND `+notReminded("visit_reminder", "appointment_id", "a.id", "a.tenant_id", "a.customer_id")+`
		ORDER BY a.scheduled_start, a.id LIMIT ?`, now, now, limit).Scan(&rows).Error
	return rows, err
}

// --- delivery (cross-tenant; every statement names the row's tenant) ---

// NewDeliveryRepository returns the data access for Deliverer.
func NewDeliveryRepository(db *gorm.DB) DeliveryRepository {
	return &repo{db: db}
}

func (r *repo) FindDueLogs(channel string, now time.Time, limit int) ([]NotificationLog, error) {
	var logs []NotificationLog
	err := r.db.Where("status = ? AND channel = ? AND (scheduled_at IS NULL OR scheduled_at <= ?)", StatusPending, channel, now).
		Order("id").Limit(limit).Find(&logs).Error
	return logs, err
}

func (r *repo) Recipient(tenantID, customerID int64) (Recipient, error) {
	var to Recipient
	err := r.db.Raw(`SELECT COALESCE(c.wechat_openid, '') AS mini_open_id,
			COALESCE((SELECT f.openid FROM wechat_mp_followers f
				WHERE f.tenant_id = c.tenant_id AND f.unionid = c.wechat_unionid AND f.subscribed
				ORDER BY f.updated_at DESC LIMIT 1), '') AS follower_open_id
		FROM customers c WHERE c.tenant_id = ? AND c.id = ? AND c.deleted_at IS NULL`,
		tenantID, customerID).Scan(&to).Error
	return to, err
}

func (r *repo) AppointmentInfo(tenantID, appointmentID int64) (AppointmentInfo, error) {
	var info AppointmentInfo
	err := r.db.Raw(`SELECT COALESCE(s.name, '') AS store_name, COALESCE(p.name, '') AS pet_name,
			COALESCE((SELECT string_agg(ai.service_name, '、' ORDER BY ai.id) FROM appointment_items ai
				WHERE ai.tenant_id = a.tenant_id AND ai.appointment_id = a.id), '') AS service_name,
			a.scheduled_start AS start
		FROM appointments a
		LEFT JOIN stores s ON s.id = a.store_id AND s.tenant_id = a.tenant_id
		LEFT JOIN pets p ON p.id = a.pet_id AND p.tenant_id = a.tenant_id
		WHERE a.tenant_id = ? AND a.id = ?`, tenantID, appointmentID).Scan(&info).Error
	return info, err
}

func (r *repo) TakeSubscription(tenantID, customerID int64, code string) (bool, error) {
	res := r.db.Exec(`UPDATE wx_subscriptions SET remaining = remaining - 1, updated_at = now()
		WHERE tenant_id = ? AND customer_id = ? AND template_code = ? AND remaining > 0`, tenantID, customerID, code)
	return res.RowsAffected == 1, res.Error
}

func (r *repo) ReturnSubscription(tenantID, customerID int64, code string) error {
	return r.db.Exec(`UPDATE wx_subscriptions SET remaining = remaining + 1, updated_at = now()
		WHERE tenant_id = ? AND customer_id = ? AND template_code = ?`, tenantID, customerID, code).Error
}

func (r *repo) MarkUnfollowed(tenantID int64, openID string) error {
	return r.db.Exec(`UPDATE wechat_mp_followers SET subscribed = false, updated_at = now()
		WHERE tenant_id = ? AND openid = ?`, tenantID, openID).Error
}

func (r *repo) FinishLog(tenantID, id int64, status, via, errMsg string, at time.Time) error {
	return r.db.Exec(`UPDATE notification_logs SET status = ?, delivered_via = ?, error = ?,
			sent_at = CASE WHEN ? = 'sent' THEN ? ELSE sent_at END
		WHERE tenant_id = ? AND id = ?`, status, via, errMsg, status, at, tenantID, id).Error
}

func (r *repo) RetryLog(tenantID, id int64, retries int16, at time.Time, errMsg string) error {
	return r.db.Exec(`UPDATE notification_logs SET retry_count = ?, scheduled_at = ?, error = ?
		WHERE tenant_id = ? AND id = ?`, retries, at, errMsg, tenantID, id).Error
}
