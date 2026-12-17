package settlement

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// Service handles settlement business logic.
type Service struct {
	repo      Repository
	members   MemberEffects
	inventory InventoryEffects
	prints    PrintJobs
	txRunner  TxRunner
}

type MemberEffects interface {
	WalletConsume(tenantID, customerID, amount, storeID, operatorID int64, remark string) error
	WalletRefund(tenantID, customerID, amount, storeID, operatorID, settlementID int64, remark string) error
	EarnPoints(tenantID, customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) (int64, error)
	ApplyPaidSpend(tenantID, customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) error
	ReverseSettlement(tenantID, customerID, amountPaid, storeID, operatorID int64, refID int64) error
}

type InventoryEffects interface {
	SaleOut(tenantID, storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error
	ReverseSaleOut(tenantID, storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error
}

type PrintJobs interface {
	CreateReceipt(tenantID, storeID, settlementID, operatorID int64, content map[string]interface{}) error
}

// Deps are the collaborators one settlement operation writes through.
// Inside a transaction they must all be bound to that transaction.
type Deps struct {
	Repo      Repository
	Members   MemberEffects
	Inventory InventoryEffects
	Prints    PrintJobs
}

// TxRunner runs fn in one database transaction, passing Deps bound to it,
// and rolls everything back if fn returns an error.
type TxRunner func(fn func(Deps) error) error

type Option func(*Service)

func WithMemberEffects(e MemberEffects) Option {
	return func(s *Service) { s.members = e }
}

func WithInventoryEffects(e InventoryEffects) Option {
	return func(s *Service) { s.inventory = e }
}

func WithPrintJobs(p PrintJobs) Option {
	return func(s *Service) { s.prints = p }
}

// WithTxRunner makes Create, Pay and Refund atomic across settlement,
// member and inventory writes. Without it each write commits on its own.
func WithTxRunner(r TxRunner) Option {
	return func(s *Service) { s.txRunner = r }
}

func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{repo: repo}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *Service) inTx(fn func(Deps) error) error {
	var err error
	if s.txRunner != nil {
		err = s.txRunner(fn)
	} else {
		err = fn(Deps{Repo: s.repo, Members: s.members, Inventory: s.inventory, Prints: s.prints})
	}
	if err == nil {
		return nil
	}
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return ae
	}
	return apperr.Internal(err)
}

// Create creates a new settlement with items in tenantID. The customer and
// every item's source must belong to the tenant (store-level sources also to
// req.StoreID); otherwise it fails as not found.
func (s *Service) Create(tenantID int64, req CreateSettlementRequest) (*Settlement, error) {
	if len(req.Items) == 0 {
		return nil, apperr.BadRequest("结算单至少需要一个项目")
	}
	totalAmount := int64(0)
	for _, item := range req.Items {
		if item.UnitPrice < 0 {
			return nil, apperr.BadRequest("单价不能为负数")
		}
		if item.Quantity < 0 {
			return nil, apperr.BadRequest("数量不能为负数")
		}
		totalAmount += item.UnitPrice * int64(itemQuantity(item))
	}

	var customerID *int64
	if req.CustomerID > 0 {
		customerID = &req.CustomerID
	}

	settlement := &Settlement{
		TenantID:    tenantID,
		StoreID:     req.StoreID,
		Code:        GenerateCode(),
		CustomerID:  customerID,
		BizType:     req.BizType,
		Status:      StatusUnpaid,
		TotalAmount: totalAmount,
		Remark:      req.Remark,
	}

	err := s.inTx(func(d Deps) error {
		if err := verifyReferences(d, tenantID, req); err != nil {
			return err
		}
		if err := d.Repo.Create(tenantID, settlement); err != nil {
			return apperr.Internal(err)
		}
		items := make([]SettlementItem, len(req.Items))
		for i, item := range req.Items {
			qty := itemQuantity(item)
			items[i] = SettlementItem{
				TenantID:     tenantID,
				SettlementID: settlement.ID,
				SourceType:   item.SourceType,
				SourceID:     item.SourceID,
				Name:         item.Name,
				UnitPrice:    item.UnitPrice,
				Quantity:     qty,
				Amount:       item.UnitPrice * int64(qty),
			}
		}
		if err := d.Repo.CreateItems(tenantID, items); err != nil {
			return apperr.Internal(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return settlement, nil
}

// itemQuantity treats a missing (zero) quantity as one.
func itemQuantity(item SettlementItemRequest) int {
	if item.Quantity == 0 {
		return 1
	}
	return item.Quantity
}

// verifyReferences checks that the customer and item sources of a new
// settlement belong to the tenant. Another tenant's row reads as missing.
func verifyReferences(d Deps, tenantID int64, req CreateSettlementRequest) error {
	if req.CustomerID > 0 {
		ok, err := d.Repo.CustomerExists(tenantID, req.CustomerID)
		if err != nil {
			return apperr.Internal(err)
		}
		if !ok {
			return apperr.NotFound("会员不存在")
		}
	}
	for _, item := range req.Items {
		if item.SourceID <= 0 {
			continue
		}
		ok, err := d.Repo.SourceExists(tenantID, req.StoreID, item.SourceType, item.SourceID)
		if err != nil {
			return apperr.Internal(err)
		}
		if !ok {
			return apperr.NotFound(sourceNotFoundMessage(item.SourceType))
		}
	}
	return nil
}

func sourceNotFoundMessage(sourceType string) string {
	switch sourceType {
	case "product":
		return "商品不存在"
	case "appointment":
		return "预约不存在"
	case "boarding_order":
		return "寄养订单不存在"
	default:
		return "结算项目来源不存在"
	}
}

// lockSettlement loads a settlement of tenantID in storeID and locks its row.
func lockSettlement(d Deps, tenantID, id, storeID int64) (*Settlement, error) {
	settlement, err := d.Repo.FindByIDForUpdate(tenantID, id, storeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("结算单不存在")
		}
		return nil, apperr.Internal(err)
	}
	return settlement, nil
}

// Pay processes payment for a settlement. The amount must equal the amount
// due. All side effects commit together or not at all.
func (s *Service) Pay(tenantID, id, storeID int64, amount int64, method string, operatorID int64) error {
	// Online payment methods return not-enabled error (dev doc §11)
	if method == PayWechat || method == PayAlipay {
		return apperr.New(errcode.PaymentNotEnabled, "线上支付未开通，请选择其他方式")
	}

	return s.inTx(func(d Deps) error {
		settlement, err := lockSettlement(d, tenantID, id, storeID)
		if err != nil {
			return err
		}
		if settlement.Status != StatusUnpaid {
			return apperr.New(errcode.StateTransitionInvalid, "仅可对未支付结算单进行收款")
		}
		due := settlement.TotalAmount - settlement.DiscountAmount
		if amount != due {
			return apperr.BadRequest("收款金额必须等于应收金额")
		}

		if method == PayWallet {
			if settlement.CustomerID == nil || d.Members == nil {
				return apperr.BadRequest("储值支付需要关联会员")
			}
			if err := d.Members.WalletConsume(tenantID, *settlement.CustomerID, amount, settlement.StoreID, operatorID, "结算消费 "+settlement.Code); err != nil {
				return err
			}
		}

		items, err := d.Repo.FindItems(tenantID, id)
		if err != nil {
			return apperr.Internal(err)
		}
		for _, item := range items {
			if item.SourceType == "product" && d.Inventory != nil {
				if err := d.Inventory.SaleOut(tenantID, settlement.StoreID, item.SourceID, item.Quantity, operatorID, "settlement", settlement.ID); err != nil {
					return err
				}
			}
		}

		now := time.Now().UTC()
		settlement.Status = StatusPaid
		settlement.PaidAmount = amount
		settlement.PaidAt = &now
		if err := d.Repo.Update(tenantID, settlement); err != nil {
			return apperr.Internal(err)
		}

		if err := d.Repo.CreatePayment(tenantID, &Payment{
			TenantID:     tenantID,
			SettlementID: id,
			Method:       method,
			Amount:       amount,
			Status:       "success",
			PaidAt:       &now,
		}); err != nil {
			return apperr.Internal(err)
		}

		if settlement.CustomerID != nil && d.Members != nil {
			if err := d.Members.ApplyPaidSpend(tenantID, *settlement.CustomerID, amount, settlement.StoreID, operatorID, "settlement", settlement.ID); err != nil {
				return err
			}
			if _, err := d.Members.EarnPoints(tenantID, *settlement.CustomerID, amount, settlement.StoreID, operatorID, "settlement", settlement.ID); err != nil {
				return err
			}
		}

		if d.Prints != nil {
			return d.Prints.CreateReceipt(tenantID, settlement.StoreID, settlement.ID, operatorID, map[string]interface{}{
				"code":        settlement.Code,
				"paid_amount": amount,
				"method":      method,
			})
		}
		return nil
	})
}

// Refund refunds a paid settlement, returns wallet payments to the wallet,
// reverses member and stock effects, and creates a red-ink reversal.
func (s *Service) Refund(tenantID, id, storeID int64, operatorID int64, reason string) error {
	return s.inTx(func(d Deps) error {
		settlement, err := lockSettlement(d, tenantID, id, storeID)
		if err != nil {
			return err
		}
		if settlement.Status != StatusPaid {
			return apperr.New(errcode.StateTransitionInvalid, "仅可对已支付结算单进行退款")
		}
		if settlement.PaidAmount <= 0 {
			// Red-ink reversals carry a negative amount and cannot be refunded.
			return apperr.New(errcode.StateTransitionInvalid, "红冲单不可退款")
		}

		items, err := d.Repo.FindItems(tenantID, id)
		if err != nil {
			return apperr.Internal(err)
		}
		payments, err := d.Repo.FindPayments(tenantID, id)
		if err != nil {
			return apperr.Internal(err)
		}

		settlement.Status = StatusRefunded
		if err := d.Repo.Update(tenantID, settlement); err != nil {
			return apperr.Internal(err)
		}

		for _, p := range payments {
			if p.Method != PayWallet || p.Status != "success" || p.Amount <= 0 {
				continue
			}
			if settlement.CustomerID == nil || d.Members == nil {
				return apperr.Internal(errors.New("wallet payment without member to refund"))
			}
			if err := d.Members.WalletRefund(tenantID, *settlement.CustomerID, p.Amount, settlement.StoreID, operatorID, settlement.ID, "退款 "+settlement.Code); err != nil {
				return err
			}
		}

		if settlement.CustomerID != nil && d.Members != nil {
			if err := d.Members.ReverseSettlement(tenantID, *settlement.CustomerID, settlement.PaidAmount, settlement.StoreID, operatorID, settlement.ID); err != nil {
				return err
			}
		}

		for _, item := range items {
			if item.SourceType == "product" && d.Inventory != nil {
				if err := d.Inventory.ReverseSaleOut(tenantID, settlement.StoreID, item.SourceID, item.Quantity, operatorID, "settlement_refund", settlement.ID); err != nil {
					return err
				}
			}
		}

		// Create red-ink reversal settlement
		now := time.Now().UTC()
		reversal := &Settlement{
			TenantID:    tenantID,
			StoreID:     settlement.StoreID,
			Code:        GenerateCode(),
			CustomerID:  settlement.CustomerID,
			BizType:     settlement.BizType,
			Status:      StatusPaid,
			TotalAmount: 0,
			PaidAmount:  -settlement.PaidAmount,
			OperatorID:  optionalID(operatorID),
			PaidAt:      &now,
			Remark:      "退款: " + reason + " (原单: " + settlement.Code + ")",
		}
		if err := d.Repo.Create(tenantID, reversal); err != nil {
			return apperr.Internal(err)
		}
		return nil
	})
}

// Void voids an unpaid settlement.
func (s *Service) Void(tenantID, id, storeID int64) error {
	return s.inTx(func(d Deps) error {
		settlement, err := lockSettlement(d, tenantID, id, storeID)
		if err != nil {
			return err
		}
		if settlement.Status != StatusUnpaid {
			return apperr.New(errcode.StateTransitionInvalid, "仅可作废未支付的结算单")
		}
		settlement.Status = StatusVoid
		if err := d.Repo.Update(tenantID, settlement); err != nil {
			return apperr.Internal(err)
		}
		return nil
	})
}

func optionalID(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	return &id
}
