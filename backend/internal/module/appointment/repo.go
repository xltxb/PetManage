package appointment

import (
	"time"

	"gorm.io/gorm"
)

// Repository defines the data access interface for appointments. Every
// method is limited to one tenant (tenantID first); storeID 0 in
// ListByStore means all stores of that tenant.
type Repository interface {
	FindByID(tenantID, id int64) (*Appointment, error)
	FindByIDWithStore(tenantID, id, storeID int64) (*Appointment, error)
	CheckResourceConflict(tenantID, storeID, stationID int64, start, end time.Time, excludeID int64) (bool, error)
	// ListStationBookings returns appointments that still hold the station
	// and overlap [start, end).
	ListStationBookings(tenantID, storeID, stationID int64, start, end time.Time) ([]Appointment, error)
	// Create inserts the appointment; a.TenantID is set to tenantID.
	Create(tenantID int64, a *Appointment) error
	// Update saves the appointment; it only touches a row of the tenant and
	// returns gorm.ErrRecordNotFound when there is none.
	Update(tenantID int64, a *Appointment) error
	// CreateItems inserts items; each item's TenantID is set to tenantID.
	CreateItems(tenantID int64, items []AppointmentItem) error
	FindItems(tenantID, appointmentID int64) ([]AppointmentItem, error)
	ListByStore(tenantID, storeID int64, status string, start, end time.Time, page, pageSize int) ([]Appointment, int64, error)
	// LockStation locks the station row so concurrent bookings for it are
	// checked for conflicts one at a time. Call it inside WithTx.
	LockStation(tenantID, storeID, stationID int64) error
	// StationExists reports whether the station is a (not deleted) station of
	// the tenant's store.
	StationExists(tenantID, storeID, stationID int64) (bool, error)
	// WithTx runs fn in a transaction (a savepoint when already in one).
	WithTx(fn func(Repository) error) error
	// ListServiceOfferings returns the store's active offerings.
	ListServiceOfferings(tenantID, storeID int64) ([]ServiceOffering, error)
	// FindServiceOffering returns one active offering of the store.
	FindServiceOffering(tenantID, id, storeID int64) (*ServiceOffering, error)
	// ListStations returns the store's active stations.
	ListStations(tenantID, storeID int64) ([]Station, error)
	// CustomerExists reports whether the customer exists in the tenant.
	CustomerExists(tenantID, customerID int64) (bool, error)
	// StaffExists reports whether the staff user exists in the tenant.
	StaffExists(tenantID, userID int64) (bool, error)
	// FindPetOwnerID returns the customer a pet of the tenant belongs to.
	FindPetOwnerID(tenantID, petID int64) (int64, error)
	// FindItemsFor returns the items of the given appointments.
	FindItemsFor(tenantID int64, appointmentIDs []int64) ([]AppointmentItem, error)
	// PetNames and CustomerNames map IDs to names; missing IDs (and IDs of
	// other tenants) are left out.
	PetNames(tenantID int64, ids []int64) (map[int64]string, error)
	CustomerNames(tenantID int64, ids []int64) (map[int64]string, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindByID(tenantID, id int64) (*Appointment, error) {
	var a Appointment
	err := r.db.Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", id, tenantID).First(&a).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *repo) FindByIDWithStore(tenantID, id, storeID int64) (*Appointment, error) {
	var a Appointment
	err := r.db.Where("id = ? AND tenant_id = ? AND store_id = ? AND deleted_at IS NULL", id, tenantID, storeID).First(&a).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *repo) CheckResourceConflict(tenantID, storeID, stationID int64, start, end time.Time, excludeID int64) (bool, error) {
	var count int64
	query := r.db.Table("appointments").
		Where("tenant_id = ? AND store_id = ? AND station_id = ? AND deleted_at IS NULL", tenantID, storeID, stationID).
		Where("status NOT IN ?", releasedStatuses).
		Where("scheduled_start < ? AND scheduled_end > ?", end, start)

	if excludeID > 0 {
		query = query.Where("id != ?", excludeID)
	}

	err := query.Count(&count).Error
	return count > 0, err
}

func (r *repo) LockStation(tenantID, storeID, stationID int64) error {
	var id int64
	err := r.db.Raw(`SELECT id FROM stations WHERE id = ? AND tenant_id = ? AND store_id = ? AND deleted_at IS NULL FOR UPDATE`,
		stationID, tenantID, storeID).Scan(&id).Error
	if err == nil && id == 0 {
		return gorm.ErrRecordNotFound
	}
	return err
}

func (r *repo) StationExists(tenantID, storeID, stationID int64) (bool, error) {
	var count int64
	err := r.db.Table("stations").
		Where("id = ? AND tenant_id = ? AND store_id = ? AND deleted_at IS NULL", stationID, tenantID, storeID).
		Count(&count).Error
	return count > 0, err
}

func (r *repo) offeringQuery(tenantID, storeID int64) *gorm.DB {
	return r.db.Table("service_offerings so").
		Select("so.id, s.name, so.price, so.duration_min").
		Joins("JOIN services s ON s.id = so.service_id AND s.tenant_id = ? AND s.deleted_at IS NULL AND s.status = 1", tenantID).
		Where("so.tenant_id = ? AND so.store_id = ? AND so.status = 1", tenantID, storeID)
}

func (r *repo) ListServiceOfferings(tenantID, storeID int64) ([]ServiceOffering, error) {
	var list []ServiceOffering
	err := r.offeringQuery(tenantID, storeID).Order("so.id ASC").Scan(&list).Error
	return list, err
}

func (r *repo) FindServiceOffering(tenantID, id, storeID int64) (*ServiceOffering, error) {
	var o ServiceOffering
	err := r.offeringQuery(tenantID, storeID).Where("so.id = ?", id).Take(&o).Error
	return &o, err
}

func (r *repo) ListStations(tenantID, storeID int64) ([]Station, error) {
	var list []Station
	err := r.db.Table("stations").Select("id, name, type").
		Where("tenant_id = ? AND store_id = ? AND status = 1 AND deleted_at IS NULL", tenantID, storeID).
		Order("id ASC").Scan(&list).Error
	return list, err
}

func (r *repo) CustomerExists(tenantID, customerID int64) (bool, error) {
	var count int64
	err := r.db.Table("customers").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", customerID, tenantID).
		Count(&count).Error
	return count > 0, err
}

func (r *repo) StaffExists(tenantID, userID int64) (bool, error) {
	var count int64
	err := r.db.Table("users").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", userID, tenantID).
		Count(&count).Error
	return count > 0, err
}

func (r *repo) FindPetOwnerID(tenantID, petID int64) (int64, error) {
	var owner struct{ CustomerID int64 }
	err := r.db.Table("pets").Select("customer_id").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", petID, tenantID).Take(&owner).Error
	return owner.CustomerID, err
}

func (r *repo) FindItemsFor(tenantID int64, appointmentIDs []int64) ([]AppointmentItem, error) {
	var items []AppointmentItem
	if len(appointmentIDs) == 0 {
		return items, nil
	}
	err := r.db.Where("tenant_id = ? AND appointment_id IN ?", tenantID, appointmentIDs).Order("id ASC").Find(&items).Error
	return items, err
}

func (r *repo) PetNames(tenantID int64, ids []int64) (map[int64]string, error) {
	return r.names("pets", tenantID, ids)
}

func (r *repo) CustomerNames(tenantID int64, ids []int64) (map[int64]string, error) {
	return r.names("customers", tenantID, ids)
}

// names reads id -> name from a tenant table that has both columns.
func (r *repo) names(table string, tenantID int64, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []NamedRef
	if err := r.db.Table(table).Select("id, name").Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.Name
	}
	return out, nil
}

func (r *repo) WithTx(fn func(Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return fn(&repo{db: tx})
	})
}

// releasedStatuses no longer hold their station.
var releasedStatuses = []string{StatusCancelled, StatusNoShow, StatusCompleted}

func (r *repo) ListStationBookings(tenantID, storeID, stationID int64, start, end time.Time) ([]Appointment, error) {
	var list []Appointment
	err := r.db.Where("tenant_id = ? AND store_id = ? AND station_id = ? AND deleted_at IS NULL", tenantID, storeID, stationID).
		Where("status NOT IN ?", releasedStatuses).
		Where("scheduled_start < ? AND scheduled_end > ?", end, start).
		Order("scheduled_start ASC").
		Find(&list).Error
	return list, err
}

func (r *repo) Create(tenantID int64, a *Appointment) error {
	a.TenantID = tenantID
	return r.db.Create(a).Error
}

func (r *repo) Update(tenantID int64, a *Appointment) error {
	// Not Save: Save falls back to an upsert by id when no row matches,
	// which would ignore the tenant condition.
	res := r.db.Model(&Appointment{ID: a.ID}).
		Where("tenant_id = ?", tenantID).
		Select("*").Omit("id", "tenant_id", "created_at").
		Updates(a)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *repo) CreateItems(tenantID int64, items []AppointmentItem) error {
	if len(items) == 0 {
		return nil
	}
	for i := range items {
		items[i].TenantID = tenantID
	}
	return r.db.Create(&items).Error
}

func (r *repo) FindItems(tenantID, appointmentID int64) ([]AppointmentItem, error) {
	var items []AppointmentItem
	err := r.db.Where("tenant_id = ? AND appointment_id = ?", tenantID, appointmentID).Find(&items).Error
	return items, err
}

func (r *repo) ListByStore(tenantID, storeID int64, status string, start, end time.Time, page, pageSize int) ([]Appointment, int64, error) {
	var list []Appointment
	var total int64

	// storeID 0 is the wildcard scope: every store of this tenant only.
	q := r.db.Where("tenant_id = ? AND deleted_at IS NULL", tenantID)
	if storeID > 0 {
		q = q.Where("store_id = ?", storeID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if !start.IsZero() {
		q = q.Where("scheduled_start >= ?", start)
	}
	if !end.IsZero() {
		q = q.Where("scheduled_start < ?", end)
	}

	if err := q.Model(&Appointment{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	err := q.Order("scheduled_start ASC").Offset(offset).Limit(pageSize).Find(&list).Error
	return list, total, err
}
