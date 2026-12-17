package boarding

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository defines the data access interface for boarding.
// Every method is limited to tenantID.
type Repository interface {
	FindRoomByID(tenantID, roomID int64) (*BoardingRoom, error)
	// FindRoomForUpdate and FindOrderForUpdate lock the row until the
	// surrounding transaction ends. Call them inside WithTx.
	FindRoomForUpdate(tenantID, roomID int64) (*BoardingRoom, error)
	FindOrderForUpdate(tenantID, id, storeID int64) (*BoardingOrder, error)
	FindFreeRoom(tenantID, storeID, roomTypeID int64) (*BoardingRoom, error)
	FindOrderByID(tenantID, id, storeID int64) (*BoardingOrder, error)
	UpdateRoom(tenantID int64, r *BoardingRoom) error
	CreateOrder(tenantID int64, o *BoardingOrder) error
	UpdateOrder(tenantID int64, o *BoardingOrder) error
	CreateCareLog(tenantID int64, cl *CareLog) error
	FindCareLogs(tenantID, orderID int64, date time.Time) ([]CareLog, error)
	ListOrders(tenantID, storeID int64, status string, page, pageSize int) ([]BoardingOrder, int64, error)
	WithTx(fn func(Repository) error) error
	// ListRooms returns the store's rooms with their type and nightly price.
	ListRooms(tenantID, storeID int64) ([]RoomOption, error)
	// Names maps IDs to names in customers, pets or boarding_rooms (code).
	CustomerNames(tenantID int64, ids []int64) (map[int64]string, error)
	PetNames(tenantID int64, ids []int64) (map[int64]string, error)
	RoomCodes(tenantID int64, ids []int64) (map[int64]string, error)
	// CustomerExists reports whether the customer belongs to the tenant.
	CustomerExists(tenantID, customerID int64) (bool, error)
	// PetOfCustomerExists reports whether the pet belongs to the tenant and
	// to customerID.
	PetOfCustomerExists(tenantID, customerID, petID int64) (bool, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindRoomByID(tenantID, roomID int64) (*BoardingRoom, error) {
	var room BoardingRoom
	err := r.db.Where("id = ? AND tenant_id = ?", roomID, tenantID).First(&room).Error
	return &room, err
}

func (r *repo) FindRoomForUpdate(tenantID, roomID int64) (*BoardingRoom, error) {
	var room BoardingRoom
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND tenant_id = ?", roomID, tenantID).First(&room).Error
	return &room, err
}

func (r *repo) FindOrderForUpdate(tenantID, id, storeID int64) (*BoardingOrder, error) {
	var o BoardingOrder
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND tenant_id = ? AND store_id = ? AND deleted_at IS NULL", id, tenantID, storeID).First(&o).Error
	return &o, err
}

func (r *repo) FindFreeRoom(tenantID, storeID, roomTypeID int64) (*BoardingRoom, error) {
	var room BoardingRoom
	err := r.db.Where("tenant_id = ? AND store_id = ? AND room_type_id = ? AND status = ?", tenantID, storeID, roomTypeID, RoomStatusFree).
		First(&room).Error
	return &room, err
}

func (r *repo) FindOrderByID(tenantID, id, storeID int64) (*BoardingOrder, error) {
	var o BoardingOrder
	err := r.db.Where("id = ? AND tenant_id = ? AND store_id = ? AND deleted_at IS NULL", id, tenantID, storeID).First(&o).Error
	return &o, err
}

// UpdateRoom writes every column of room, limited to the tenant's row.
func (r *repo) UpdateRoom(tenantID int64, room *BoardingRoom) error {
	room.TenantID = tenantID
	return r.db.Model(room).Where("tenant_id = ?", tenantID).Select("*").Updates(room).Error
}

func (r *repo) CreateOrder(tenantID int64, o *BoardingOrder) error {
	o.TenantID = tenantID
	return r.db.Create(o).Error
}

// UpdateOrder writes every column of o, limited to the tenant's row.
func (r *repo) UpdateOrder(tenantID int64, o *BoardingOrder) error {
	o.TenantID = tenantID
	return r.db.Model(o).Where("tenant_id = ?", tenantID).Select("*").Updates(o).Error
}

func (r *repo) CreateCareLog(tenantID int64, cl *CareLog) error {
	cl.TenantID = tenantID
	return r.db.Create(cl).Error
}

func (r *repo) FindCareLogs(tenantID, orderID int64, date time.Time) ([]CareLog, error) {
	var logs []CareLog
	err := r.db.Where("tenant_id = ? AND boarding_order_id = ? AND log_date = ?", tenantID, orderID, date.Format("2006-01-02")).
		Find(&logs).Error
	return logs, err
}

func (r *repo) ListOrders(tenantID, storeID int64, status string, page, pageSize int) ([]BoardingOrder, int64, error) {
	var list []BoardingOrder
	var total int64
	q := r.db.Where("tenant_id = ? AND store_id = ? AND deleted_at IS NULL", tenantID, storeID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	q.Model(&BoardingOrder{}).Count(&total)
	offset := (page - 1) * pageSize
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&list).Error
	return list, total, err
}

func (r *repo) ListRooms(tenantID, storeID int64) ([]RoomOption, error) {
	var rooms []RoomOption
	err := r.db.Table("boarding_rooms br").
		Select("br.id, br.code, br.status, rt.id AS room_type_id, rt.code AS room_type_code, rt.name AS room_type_name, rt.price_per_night").
		Joins("JOIN room_types rt ON rt.id = br.room_type_id AND rt.tenant_id = ?", tenantID).
		Where("br.tenant_id = ? AND br.store_id = ?", tenantID, storeID).
		Order("rt.sort, br.sort, br.code").
		Scan(&rooms).Error
	return rooms, err
}

func (r *repo) CustomerNames(tenantID int64, ids []int64) (map[int64]string, error) {
	return r.lookup("customers", "name", tenantID, ids)
}

func (r *repo) PetNames(tenantID int64, ids []int64) (map[int64]string, error) {
	return r.lookup("pets", "name", tenantID, ids)
}

func (r *repo) RoomCodes(tenantID int64, ids []int64) (map[int64]string, error) {
	return r.lookup("boarding_rooms", "code", tenantID, ids)
}

// lookup reads id -> column for the given ids of the tenant.
func (r *repo) lookup(table, column string, tenantID int64, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID    int64
		Value string
	}
	err := r.db.Table(table).Select("id, "+column+" AS value").
		Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.Value
	}
	return out, nil
}

func (r *repo) CustomerExists(tenantID, customerID int64) (bool, error) {
	var count int64
	err := r.db.Table("customers").Where("id = ? AND tenant_id = ?", customerID, tenantID).Count(&count).Error
	return count > 0, err
}

func (r *repo) PetOfCustomerExists(tenantID, customerID, petID int64) (bool, error) {
	var count int64
	err := r.db.Table("pets").
		Where("id = ? AND tenant_id = ? AND customer_id = ?", petID, tenantID, customerID).Count(&count).Error
	return count > 0, err
}

func (r *repo) WithTx(fn func(Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return fn(&repo{db: tx})
	})
}
