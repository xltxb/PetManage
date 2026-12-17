package boarding

import (
	"errors"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/settlement"
	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// Service handles boarding business logic.
type Service struct {
	repo        Repository
	settlements SettlementCreator
	txRunner    TxRunner
}

// TxRunner runs fn in one database transaction, passing a boarding
// repository and a settlement creator both bound to it.
type TxRunner func(fn func(Repository, SettlementCreator) error) error

type SettlementCreator interface {
	Create(settlement.CreateSettlementRequest) (*settlement.Settlement, error)
}

type Option func(*Service)

func WithSettlementCreator(c SettlementCreator) Option {
	return func(s *Service) {
		s.settlements = c
	}
}

// WithTxRunner makes check-out create its settlement in the same
// transaction as the order update, so a failure leaves no orphan settlement.
func WithTxRunner(r TxRunner) Option {
	return func(s *Service) {
		s.txRunner = r
	}
}

func (s *Service) inTx(fn func(Repository, SettlementCreator) error) error {
	if s.txRunner != nil {
		return s.txRunner(fn)
	}
	return s.repo.WithTx(func(r Repository) error { return fn(r, s.settlements) })
}

func asAppErr(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return ae
	}
	return apperr.Internal(err)
}

func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{repo: repo}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// CalculateNights computes the number of billable nights.
// Formula: ceil((checkOut - checkIn) / 24h), minimum 1 night.
func CalculateNights(checkIn, checkOut time.Time) int {
	duration := checkOut.Sub(checkIn)
	if duration <= 0 {
		return 1
	}
	hours := duration.Hours()
	nights := int(math.Ceil(hours / 24.0))
	if nights < 1 {
		nights = 1
	}
	return nights
}

// CheckIn creates a boarding order and marks the room as occupied.
// The room row is locked so two check-ins cannot take the same room.
func (s *Service) CheckIn(req CheckInRequest) (*BoardingOrder, error) {
	if req.PricePerNight <= 0 {
		return nil, apperr.BadRequest("每晚价格必须大于0")
	}

	var order *BoardingOrder
	err := s.repo.WithTx(func(r Repository) error {
		room, err := r.FindRoomForUpdate(req.RoomID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.NotFound("笼位不存在")
			}
			return apperr.Internal(err)
		}
		if room.StoreID != req.StoreID {
			// Rooms of other stores are reported as missing, not as forbidden.
			return apperr.NotFound("笼位不存在")
		}
		if room.Status != RoomStatusFree {
			return apperr.New(errcode.ResourceConflict, "该笼位不可用（当前状态: "+roomStatusLabel(room.Status)+"）")
		}

		now := time.Now().UTC()
		source := req.Source
		if source == 0 {
			source = 1
		}

		order = &BoardingOrder{
			StoreID:          req.StoreID,
			CustomerID:       req.CustomerID,
			PetID:            req.PetID,
			RoomID:           &req.RoomID,
			RoomTypeSnapshot: req.RoomTypeCode,
			PricePerNight:    req.PricePerNight,
			Status:           StatusCheckedIn,
			Source:           source,
			PlannedCheckIn:   req.PlannedCheckIn,
			PlannedCheckOut:  req.PlannedCheckOut,
			ActualCheckIn:    &now,
			Remark:           req.Remark,
		}
		if err := r.CreateOrder(order); err != nil {
			return apperr.Internal(err)
		}

		room.Status = RoomStatusOccupied
		if err := r.UpdateRoom(room); err != nil {
			return apperr.Internal(err)
		}
		return nil
	})
	if err != nil {
		return nil, asAppErr(err)
	}
	return order, nil
}

// CheckOut completes a boarding order and calculates billing.
func (s *Service) CheckOut(id, storeID int64) (*CheckOutResponse, error) {
	var response CheckOutResponse
	err := s.inTx(func(txRepo Repository, settlements SettlementCreator) error {
		order, err := txRepo.FindOrderForUpdate(id, storeID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.NotFound("寄养订单不存在")
			}
			return apperr.Internal(err)
		}

		if order.Status != StatusCheckedIn {
			return apperr.New(errcode.StateTransitionInvalid, "仅可在住状态的订单办理退房")
		}

		now := time.Now().UTC()
		nights := CalculateNights(*order.ActualCheckIn, now)
		totalAmount := int64(nights) * order.PricePerNight

		order.Status = StatusCheckedOut
		order.ActualCheckOut = &now
		order.Nights = &nights
		order.TotalAmount = &totalAmount

		if settlements != nil {
			created, err := settlements.Create(settlement.CreateSettlementRequest{
				StoreID:    order.StoreID,
				CustomerID: order.CustomerID,
				BizType:    settlement.BizBoarding,
				Items: []settlement.SettlementItemRequest{{
					SourceType: "boarding_order",
					SourceID:   order.ID,
					Name:       "寄养服务",
					UnitPrice:  order.PricePerNight,
					Quantity:   nights,
				}},
			})
			if err != nil {
				return err
			}
			order.SettlementID = &created.ID
		}

		if err := txRepo.UpdateOrder(order); err != nil {
			return apperr.Internal(err)
		}

		// Mark room as cleaning
		if order.RoomID != nil {
			room, err := txRepo.FindRoomForUpdate(*order.RoomID)
			if err == nil {
				room.Status = RoomStatusCleaning
				if err := txRepo.UpdateRoom(room); err != nil {
					return apperr.Internal(err)
				}
			}
		}

		response = CheckOutResponse{
			Order:       order,
			Nights:      nights,
			TotalAmount: totalAmount,
		}
		return nil
	})
	if err != nil {
		if appErr, ok := err.(*apperr.AppError); ok {
			return nil, appErr
		}
		return nil, apperr.Internal(err)
	}
	return &response, nil
}

func (s *Service) Cancel(id, storeID, operatorID int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return apperr.BadRequest("异常取消必须填写原因")
	}

	err := s.repo.WithTx(func(txRepo Repository) error {
		order, err := txRepo.FindOrderForUpdate(id, storeID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.NotFound("寄养订单不存在")
			}
			return apperr.Internal(err)
		}

		if order.Status != StatusCheckedIn {
			return apperr.New(errcode.StateTransitionInvalid, "仅可取消在住状态的寄养订单")
		}

		order.Status = StatusCancelled
		if order.Remark == "" {
			order.Remark = "异常取消: " + reason
		} else {
			order.Remark += "\n异常取消: " + reason
		}

		if err := txRepo.UpdateOrder(order); err != nil {
			return apperr.Internal(err)
		}

		if order.RoomID != nil {
			room, err := txRepo.FindRoomForUpdate(*order.RoomID)
			if err == nil {
				room.Status = RoomStatusFree
				if err := txRepo.UpdateRoom(room); err != nil {
					return apperr.Internal(err)
				}
			}
		}

		return nil
	})
	if err != nil {
		if appErr, ok := err.(*apperr.AppError); ok {
			return appErr
		}
		return apperr.Internal(err)
	}
	return nil
}

// LogCare records a care task for a boarding order.
func (s *Service) LogCare(orderID, storeID int64, task, status, note string, operatorID int64) error {
	order, err := s.repo.FindOrderByID(orderID, storeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("寄养订单不存在")
		}
		return apperr.Internal(err)
	}

	if order.Status != StatusCheckedIn {
		return apperr.New(errcode.StateTransitionInvalid, "仅可对在住订单登记照护记录")
	}

	var doneAt *time.Time
	if status == CareStatusDone {
		now := time.Now().UTC()
		doneAt = &now
	}

	var opID *int64
	if operatorID > 0 {
		opID = &operatorID
	}

	cl := &CareLog{
		BoardingOrderID: orderID,
		StoreID:         storeID,
		Task:            task,
		Status:          status,
		DoneAt:          doneAt,
		OperatorID:      opID,
		Note:            note,
		LogDate:         time.Now().UTC(),
	}

	return s.repo.CreateCareLog(cl)
}

// GetOrder returns a boarding order by ID with store validation.
func (s *Service) GetOrder(id, storeID int64) (*BoardingOrder, error) {
	return s.repo.FindOrderByID(id, storeID)
}

// ListOrders returns paginated boarding orders for a store.
func (s *Service) ListOrders(storeID int64, status string, page, pageSize int) ([]BoardingOrderView, int64, error) {
	orders, total, err := s.repo.ListOrders(storeID, status, page, pageSize)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}

	// One query per kind of name rather than per order.
	var customerIDs, petIDs, roomIDs []int64
	for _, o := range orders {
		customerIDs = append(customerIDs, o.CustomerID)
		petIDs = append(petIDs, o.PetID)
		if o.RoomID != nil {
			roomIDs = append(roomIDs, *o.RoomID)
		}
	}
	customers, err := s.repo.CustomerNames(customerIDs)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	pets, err := s.repo.PetNames(petIDs)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	rooms, err := s.repo.RoomCodes(roomIDs)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}

	views := make([]BoardingOrderView, len(orders))
	for i, o := range orders {
		views[i] = BoardingOrderView{BoardingOrder: o, CustomerName: customers[o.CustomerID], PetName: pets[o.PetID]}
		if o.RoomID != nil {
			views[i].RoomCode = rooms[*o.RoomID]
		}
	}
	return views, total, nil
}

// ListRooms returns the store's rooms for the check-in form.
func (s *Service) ListRooms(storeID int64) ([]RoomOption, error) {
	rooms, err := s.repo.ListRooms(storeID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if rooms == nil {
		rooms = []RoomOption{}
	}
	return rooms, nil
}

// GetCareLogs returns today's care logs for an order in storeID.
func (s *Service) GetCareLogs(orderID, storeID int64) ([]CareLog, error) {
	if _, err := s.repo.FindOrderByID(orderID, storeID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("寄养订单不存在")
		}
		return nil, apperr.Internal(err)
	}
	return s.repo.FindCareLogs(orderID, time.Now())
}

func roomStatusLabel(s string) string {
	switch s {
	case RoomStatusFree:
		return "空闲"
	case RoomStatusOccupied:
		return "已占用"
	case RoomStatusCleaning:
		return "清洁中"
	case RoomStatusMaintenance:
		return "维护中"
	default:
		return s
	}
}
