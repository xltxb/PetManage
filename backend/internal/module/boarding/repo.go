package boarding

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository defines the data access interface for boarding.
type Repository interface {
	FindRoomByID(roomID int64) (*BoardingRoom, error)
	// FindRoomForUpdate and FindOrderForUpdate lock the row until the
	// surrounding transaction ends. Call them inside WithTx.
	FindRoomForUpdate(roomID int64) (*BoardingRoom, error)
	FindOrderForUpdate(id, storeID int64) (*BoardingOrder, error)
	FindFreeRoom(storeID, roomTypeID int64) (*BoardingRoom, error)
	FindOrderByID(id, storeID int64) (*BoardingOrder, error)
	UpdateRoom(r *BoardingRoom) error
	CreateOrder(o *BoardingOrder) error
	UpdateOrder(o *BoardingOrder) error
	CreateCareLog(cl *CareLog) error
	FindCareLogs(orderID int64, date time.Time) ([]CareLog, error)
	ListOrders(storeID int64, status string, page, pageSize int) ([]BoardingOrder, int64, error)
	WithTx(fn func(Repository) error) error
	// ListRooms returns the store's rooms with their type and nightly price.
	ListRooms(storeID int64) ([]RoomOption, error)
	// Names maps IDs to names in customers, pets or boarding_rooms (code).
	CustomerNames(ids []int64) (map[int64]string, error)
	PetNames(ids []int64) (map[int64]string, error)
	RoomCodes(ids []int64) (map[int64]string, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindRoomByID(roomID int64) (*BoardingRoom, error) {
	var room BoardingRoom
	err := r.db.First(&room, roomID).Error
	return &room, err
}

func (r *repo) FindRoomForUpdate(roomID int64) (*BoardingRoom, error) {
	var room BoardingRoom
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&room, roomID).Error
	return &room, err
}

func (r *repo) FindOrderForUpdate(id, storeID int64) (*BoardingOrder, error) {
	var o BoardingOrder
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND store_id = ? AND deleted_at IS NULL", id, storeID).First(&o).Error
	return &o, err
}

func (r *repo) FindFreeRoom(storeID, roomTypeID int64) (*BoardingRoom, error) {
	var room BoardingRoom
	err := r.db.Where("store_id = ? AND room_type_id = ? AND status = ?", storeID, roomTypeID, RoomStatusFree).
		First(&room).Error
	return &room, err
}

func (r *repo) FindOrderByID(id, storeID int64) (*BoardingOrder, error) {
	var o BoardingOrder
	err := r.db.Where("id = ? AND store_id = ? AND deleted_at IS NULL", id, storeID).First(&o).Error
	return &o, err
}

func (r *repo) UpdateRoom(room *BoardingRoom) error {
	return r.db.Save(room).Error
}

func (r *repo) CreateOrder(o *BoardingOrder) error {
	return r.db.Create(o).Error
}

func (r *repo) UpdateOrder(o *BoardingOrder) error {
	return r.db.Save(o).Error
}

func (r *repo) CreateCareLog(cl *CareLog) error {
	return r.db.Create(cl).Error
}

func (r *repo) FindCareLogs(orderID int64, date time.Time) ([]CareLog, error) {
	var logs []CareLog
	err := r.db.Where("boarding_order_id = ? AND log_date = ?", orderID, date.Format("2006-01-02")).
		Find(&logs).Error
	return logs, err
}

func (r *repo) ListOrders(storeID int64, status string, page, pageSize int) ([]BoardingOrder, int64, error) {
	var list []BoardingOrder
	var total int64
	q := r.db.Where("store_id = ? AND deleted_at IS NULL", storeID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	q.Model(&BoardingOrder{}).Count(&total)
	offset := (page - 1) * pageSize
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&list).Error
	return list, total, err
}

func (r *repo) ListRooms(storeID int64) ([]RoomOption, error) {
	var rooms []RoomOption
	err := r.db.Table("boarding_rooms br").
		Select("br.id, br.code, br.status, rt.id AS room_type_id, rt.code AS room_type_code, rt.name AS room_type_name, rt.price_per_night").
		Joins("JOIN room_types rt ON rt.id = br.room_type_id").
		Where("br.store_id = ?", storeID).
		Order("rt.sort, br.sort, br.code").
		Scan(&rooms).Error
	return rooms, err
}

func (r *repo) CustomerNames(ids []int64) (map[int64]string, error) {
	return r.lookup("customers", "name", ids)
}

func (r *repo) PetNames(ids []int64) (map[int64]string, error) {
	return r.lookup("pets", "name", ids)
}

func (r *repo) RoomCodes(ids []int64) (map[int64]string, error) {
	return r.lookup("boarding_rooms", "code", ids)
}

// lookup reads id -> column for the given ids.
func (r *repo) lookup(table, column string, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID    int64
		Value string
	}
	err := r.db.Table(table).Select("id, "+column+" AS value").Where("id IN ?", ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.Value
	}
	return out, nil
}

func (r *repo) WithTx(fn func(Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return fn(&repo{db: tx})
	})
}
