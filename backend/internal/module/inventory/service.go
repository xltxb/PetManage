package inventory

import (
	"strconv"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// Service handles inventory business logic.
type Service struct {
	repo     Repository
	notifier Notifier
	settings SettingsProvider
}

type Notifier interface {
	Send(notification.SendRequest) error
}

type SettingsProvider interface {
	GetAll(tenantID, storeID int64) (map[string]interface{}, error)
}

type Option func(*Service)

func WithNotifier(n Notifier) Option {
	return func(s *Service) {
		s.notifier = n
	}
}

func WithSettings(p SettingsProvider) Option {
	return func(s *Service) {
		s.settings = p
	}
}

func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{repo: repo}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SaleOut deducts quantity from the tenant's inventory in storeID.
func (s *Service) SaleOut(tenantID, storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error {
	return s.repo.WithTx(func(txRepo Repository) error {
		inv, err := txRepo.GetInventoryForUpdate(tenantID, storeID, productID)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return apperr.NotFound("库存记录不存在")
			}
			return apperr.Internal(err)
		}

		allowNegative, err := s.allowNegativeStock(tenantID, storeID)
		if err != nil {
			return err
		}
		if inv.Quantity < quantity && !allowNegative {
			return apperr.New(errcode.InsufficientStock, "库存不足，当前库存: "+itoa(inv.Quantity))
		}

		newQty := inv.Quantity - quantity
		inv.Quantity = newQty
		inv.HasAlert = newQty <= inv.SafetyStock && inv.SafetyStock > 0

		if err := txRepo.UpdateInventory(tenantID, inv); err != nil {
			return apperr.Internal(err)
		}

		var opID *int64
		if operatorID > 0 {
			opID = &operatorID
		}

		tx := &StockTransaction{
			TenantID: tenantID, StoreID: storeID, ProductID: productID, Type: TxSaleOut,
			Quantity: -quantity, BalanceAfter: newQty,
			RefType: refType, RefID: refID, OperatorID: opID,
		}
		if err := txRepo.CreateTransaction(tenantID, tx); err != nil {
			return apperr.Internal(err)
		}

		if inv.HasAlert && s.notifier != nil {
			return s.notifier.Send(notification.SendRequest{
				TenantID:     tenantID,
				StoreID:      storeID,
				TemplateCode: "stock_low",
				Channel:      notification.ChannelInApp,
				Payload: map[string]string{
					"product_id": strconv.FormatInt(productID, 10),
					"quantity":   strconv.Itoa(newQty),
				},
			})
		}
		return nil
	})
}

func (s *Service) allowNegativeStock(tenantID, storeID int64) (bool, error) {
	if s.settings == nil {
		return false, nil
	}
	settings, err := s.settings.GetAll(tenantID, storeID)
	if err != nil {
		return false, apperr.Internal(err)
	}
	allowNegative, ok := settings["inventory.allow_negative"].(bool)
	if !ok {
		return false, nil
	}
	return allowNegative, nil
}

// PurchaseIn adds quantity to inventory.
func (s *Service) PurchaseIn(tenantID, storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error {
	return s.repo.WithTx(func(txRepo Repository) error {
		inv, err := txRepo.GetInventoryForUpdate(tenantID, storeID, productID)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return apperr.NotFound("库存记录不存在")
			}
			return apperr.Internal(err)
		}

		newQty := inv.Quantity + quantity
		inv.Quantity = newQty
		inv.HasAlert = newQty <= inv.SafetyStock && inv.SafetyStock > 0

		if err := txRepo.UpdateInventory(tenantID, inv); err != nil {
			return apperr.Internal(err)
		}

		var opID *int64
		if operatorID > 0 {
			opID = &operatorID
		}

		tx := &StockTransaction{
			TenantID: tenantID, StoreID: storeID, ProductID: productID, Type: TxPurchaseIn,
			Quantity: quantity, BalanceAfter: newQty,
			RefType: refType, RefID: refID, OperatorID: opID,
		}
		return txRepo.CreateTransaction(tenantID, tx)
	})
}

// ReverseSaleOut restores stock for a refunded sale.
func (s *Service) ReverseSaleOut(tenantID, storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error {
	return s.PurchaseIn(tenantID, storeID, productID, quantity, operatorID, refType, refID)
}

// Adjust adjusts inventory quantity (requires reason).
func (s *Service) Adjust(tenantID, storeID, productID int64, delta int, operatorID int64, remark string) error {
	if remark == "" {
		return apperr.BadRequest("盘点调整必须填写原因")
	}

	inv, err := s.repo.GetInventory(tenantID, storeID, productID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.NotFound("库存记录不存在")
		}
		return apperr.Internal(err)
	}

	newQty := inv.Quantity + delta
	if newQty < 0 {
		return apperr.New(errcode.InsufficientStock, "调整后库存不可为负")
	}

	inv.Quantity = newQty
	inv.HasAlert = newQty <= inv.SafetyStock && inv.SafetyStock > 0

	if err := s.repo.UpdateInventory(tenantID, inv); err != nil {
		return apperr.Internal(err)
	}

	var opID *int64
	if operatorID > 0 {
		opID = &operatorID
	}

	tx := &StockTransaction{
		TenantID: tenantID, StoreID: storeID, ProductID: productID, Type: TxAdjust,
		Quantity: delta, BalanceAfter: newQty,
		OperatorID: opID, Remark: remark,
	}
	return s.repo.CreateTransaction(tenantID, tx)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	if neg {
		s = "-" + s
	}
	return s
}
