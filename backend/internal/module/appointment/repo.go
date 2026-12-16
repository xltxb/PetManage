package appointment

import (
	"time"

	"gorm.io/gorm"
)

// Repository defines the data access interface for appointments.
type Repository interface {
	FindByID(id int64) (*Appointment, error)
	FindByIDWithStore(id, storeID int64) (*Appointment, error)
	CheckResourceConflict(storeID, stationID int64, start, end time.Time, excludeID int64) (bool, error)
	// ListStationBookings returns appointments that still hold the station
	// and overlap [start, end).
	ListStationBookings(storeID, stationID int64, start, end time.Time) ([]Appointment, error)
	Create(a *Appointment) error
	Update(a *Appointment) error
	CreateItems(items []AppointmentItem) error
	FindItems(appointmentID int64) ([]AppointmentItem, error)
	ListByStore(storeID int64, status string, start, end time.Time, page, pageSize int) ([]Appointment, int64, error)
	// LockStation locks the station row so concurrent bookings for it are
	// checked for conflicts one at a time. Call it inside WithTx.
	LockStation(storeID, stationID int64) error
	// WithTx runs fn in a transaction (a savepoint when already in one).
	WithTx(fn func(Repository) error) error
	// ListServiceOfferings returns the store's active offerings.
	ListServiceOfferings(storeID int64) ([]ServiceOffering, error)
	// FindServiceOffering returns one active offering of the store.
	FindServiceOffering(id, storeID int64) (*ServiceOffering, error)
	// ListStations returns the store's active stations.
	ListStations(storeID int64) ([]Station, error)
	// FindPetOwnerID returns the customer a pet belongs to.
	FindPetOwnerID(petID int64) (int64, error)
	// FindItemsFor returns the items of the given appointments.
	FindItemsFor(appointmentIDs []int64) ([]AppointmentItem, error)
	// PetNames and CustomerNames map IDs to names; missing IDs are left out.
	PetNames(ids []int64) (map[int64]string, error)
	CustomerNames(ids []int64) (map[int64]string, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindByID(id int64) (*Appointment, error) {
	var a Appointment
	err := r.db.Where("id = ? AND deleted_at IS NULL", id).First(&a).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *repo) FindByIDWithStore(id, storeID int64) (*Appointment, error) {
	var a Appointment
	err := r.db.Where("id = ? AND store_id = ? AND deleted_at IS NULL", id, storeID).First(&a).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *repo) CheckResourceConflict(storeID, stationID int64, start, end time.Time, excludeID int64) (bool, error) {
	var count int64
	query := r.db.Table("appointments").
		Where("store_id = ? AND station_id = ? AND deleted_at IS NULL", storeID, stationID).
		Where("status NOT IN ?", releasedStatuses).
		Where("scheduled_start < ? AND scheduled_end > ?", end, start)

	if excludeID > 0 {
		query = query.Where("id != ?", excludeID)
	}

	err := query.Count(&count).Error
	return count > 0, err
}

func (r *repo) LockStation(storeID, stationID int64) error {
	var id int64
	err := r.db.Raw(`SELECT id FROM stations WHERE id = ? AND store_id = ? AND deleted_at IS NULL FOR UPDATE`,
		stationID, storeID).Scan(&id).Error
	if err == nil && id == 0 {
		return gorm.ErrRecordNotFound
	}
	return err
}

func (r *repo) offeringQuery(storeID int64) *gorm.DB {
	return r.db.Table("service_offerings so").
		Select("so.id, s.name, so.price, so.duration_min").
		Joins("JOIN services s ON s.id = so.service_id AND s.deleted_at IS NULL AND s.status = 1").
		Where("so.store_id = ? AND so.status = 1", storeID)
}

func (r *repo) ListServiceOfferings(storeID int64) ([]ServiceOffering, error) {
	var list []ServiceOffering
	err := r.offeringQuery(storeID).Order("so.id ASC").Scan(&list).Error
	return list, err
}

func (r *repo) FindServiceOffering(id, storeID int64) (*ServiceOffering, error) {
	var o ServiceOffering
	err := r.offeringQuery(storeID).Where("so.id = ?", id).Take(&o).Error
	return &o, err
}

func (r *repo) ListStations(storeID int64) ([]Station, error) {
	var list []Station
	err := r.db.Table("stations").Select("id, name, type").
		Where("store_id = ? AND status = 1 AND deleted_at IS NULL", storeID).
		Order("id ASC").Scan(&list).Error
	return list, err
}

func (r *repo) FindPetOwnerID(petID int64) (int64, error) {
	var owner struct{ CustomerID int64 }
	err := r.db.Table("pets").Select("customer_id").
		Where("id = ? AND deleted_at IS NULL", petID).Take(&owner).Error
	return owner.CustomerID, err
}

func (r *repo) FindItemsFor(appointmentIDs []int64) ([]AppointmentItem, error) {
	var items []AppointmentItem
	if len(appointmentIDs) == 0 {
		return items, nil
	}
	err := r.db.Where("appointment_id IN ?", appointmentIDs).Order("id ASC").Find(&items).Error
	return items, err
}

func (r *repo) PetNames(ids []int64) (map[int64]string, error) {
	return r.names("pets", ids)
}

func (r *repo) CustomerNames(ids []int64) (map[int64]string, error) {
	return r.names("customers", ids)
}

// names reads id -> name from a table that has both columns.
func (r *repo) names(table string, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []NamedRef
	if err := r.db.Table(table).Select("id, name").Where("id IN ?", ids).Scan(&rows).Error; err != nil {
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

func (r *repo) ListStationBookings(storeID, stationID int64, start, end time.Time) ([]Appointment, error) {
	var list []Appointment
	err := r.db.Where("store_id = ? AND station_id = ? AND deleted_at IS NULL", storeID, stationID).
		Where("status NOT IN ?", releasedStatuses).
		Where("scheduled_start < ? AND scheduled_end > ?", end, start).
		Order("scheduled_start ASC").
		Find(&list).Error
	return list, err
}

func (r *repo) Create(a *Appointment) error {
	return r.db.Create(a).Error
}

func (r *repo) Update(a *Appointment) error {
	return r.db.Save(a).Error
}

func (r *repo) CreateItems(items []AppointmentItem) error {
	if len(items) == 0 {
		return nil
	}
	return r.db.Create(&items).Error
}

func (r *repo) FindItems(appointmentID int64) ([]AppointmentItem, error) {
	var items []AppointmentItem
	err := r.db.Where("appointment_id = ?", appointmentID).Find(&items).Error
	return items, err
}

func (r *repo) ListByStore(storeID int64, status string, start, end time.Time, page, pageSize int) ([]Appointment, int64, error) {
	var list []Appointment
	var total int64

	q := r.db.Where("deleted_at IS NULL")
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
