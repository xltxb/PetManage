package notification

import (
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
	// FindVaccineDue is a cross-tenant background query; every returned row
	// carries the TenantID of its pet.
	FindVaccineDue(now time.Time, days int) ([]VaccineDuePet, error)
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
	var t NotificationTemplate
	err := r.db.Where("code = ? AND channel = ? AND status = 1 AND (tenant_id = ? OR tenant_id IS NULL)", code, channel, tenantID).
		Order("tenant_id NULLS LAST").First(&t).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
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

func (r *repo) FindVaccineDue(now time.Time, days int) ([]VaccineDuePet, error) {
	var rows []VaccineDuePet
	err := r.db.Table("pet_health_records phr").
		Select("p.tenant_id, p.store_id, p.customer_id, p.id AS pet_id, p.name AS pet_name, phr.next_due_at AS due_at").
		Joins("JOIN pets p ON p.id = phr.pet_id AND p.tenant_id = phr.tenant_id AND p.deleted_at IS NULL").
		Where("phr.type = ? AND phr.next_due_at >= ? AND phr.next_due_at < ?", "vaccine", now, now.AddDate(0, 0, days)).
		Order("p.tenant_id, phr.id").
		Scan(&rows).Error
	return rows, err
}
