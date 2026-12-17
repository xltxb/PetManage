package member

import (
	"errors"
	"math"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// Service handles member business logic.
type Service struct {
	repo     Repository
	settings SettingsProvider
}

type SettingsProvider interface {
	GetAll(tenantID, storeID int64) (map[string]interface{}, error)
}

type Option func(*Service)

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

// Recharge adds stored value to a customer's wallet.
func (s *Service) Recharge(tenantID, customerID, amount, storeID, operatorID int64, remark string) error {
	if amount <= 0 {
		return apperr.BadRequest("充值金额必须大于0")
	}
	return s.changeWallet(walletChange{
		tenantID: tenantID, customerID: customerID, delta: amount, storeID: storeID, operatorID: operatorID,
		txType: TxRecharge, remark: remark,
	})
}

// WalletConsume deducts from the wallet balance.
func (s *Service) WalletConsume(tenantID, customerID, amount, storeID, operatorID int64, remark string) error {
	if amount < 0 {
		// A negative consume would credit the wallet.
		return apperr.BadRequest("消费金额不能为负数")
	}
	return s.changeWallet(walletChange{
		tenantID: tenantID, customerID: customerID, delta: -amount, storeID: storeID, operatorID: operatorID,
		txType: TxConsume, remark: remark,
	})
}

// WalletRefund returns a refunded wallet payment to the customer's wallet.
func (s *Service) WalletRefund(tenantID, customerID, amount, storeID, operatorID, settlementID int64, remark string) error {
	if amount <= 0 {
		return apperr.BadRequest("退款金额必须大于0")
	}
	return s.changeWallet(walletChange{
		tenantID: tenantID, customerID: customerID, delta: amount, storeID: storeID, operatorID: operatorID,
		txType: TxRefund, refType: "settlement", refID: settlementID, remark: remark,
	})
}

// WalletAdjust manually adjusts wallet balance (requires reason).
// The balance may not go below zero.
func (s *Service) WalletAdjust(tenantID, customerID, amount, storeID, operatorID int64, remark string) error {
	if remark == "" {
		return apperr.BadRequest("人工调整必须填写原因")
	}
	return s.changeWallet(walletChange{
		tenantID: tenantID, customerID: customerID, delta: amount, storeID: storeID, operatorID: operatorID,
		txType: TxAdjust, remark: remark,
	})
}

type walletChange struct {
	tenantID, customerID, delta, storeID, operatorID int64
	txType, refType, remark                          string
	refID                                            int64
}

// changeWallet locks the customer row, applies the change and writes the
// ledger entry in one transaction, so concurrent changes cannot be lost.
func (s *Service) changeWallet(ch walletChange) error {
	return asAppErr(s.repo.WithTx(func(r Repository) error {
		c, err := lockCustomer(r, ch.tenantID, ch.customerID)
		if err != nil {
			return err
		}
		newBalance := c.WalletBalance + ch.delta
		if newBalance < 0 {
			return apperr.New(errcode.InsufficientWallet, "储值余额不足")
		}
		c.WalletBalance = newBalance
		if err := r.UpdateCustomer(ch.tenantID, c); err != nil {
			return apperr.Internal(err)
		}
		if err := r.CreateWalletTx(ch.tenantID, &WalletTransaction{
			TenantID: ch.tenantID, CustomerID: ch.customerID, StoreID: ch.storeID, Type: ch.txType,
			Amount: ch.delta, BalanceAfter: newBalance,
			RefType: ch.refType, RefID: ch.refID,
			OperatorID: optionalID(ch.operatorID), Remark: ch.remark,
		}); err != nil {
			return apperr.Internal(err)
		}
		return nil
	}))
}

func lockCustomer(r Repository, tenantID, customerID int64) (*Customer, error) {
	c, err := r.FindCustomerForUpdate(tenantID, customerID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("会员不存在")
		}
		return nil, apperr.Internal(err)
	}
	return c, nil
}

func optionalID(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	return &id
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

// EarnPoints calculates and awards points for a successful payment.
// amountPaid is in cents (分). Returns points earned.
// Rule: points = floor(amountPaid/100 * tier.points_rate). Recharge doesn't earn points.
func (s *Service) EarnPoints(tenantID, customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) (int64, error) {
	var earned int64
	err := s.repo.WithTx(func(r Repository) error {
		c, err := r.FindCustomerForUpdate(tenantID, customerID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil // silently skip for non-existent members
			}
			return apperr.Internal(err)
		}

		tiers, err := r.GetTiers(tenantID)
		if err != nil {
			return apperr.Internal(err)
		}
		pts, err := s.pointsForAmount(tenantID, storeID, amountPaid, tierFor(tiers, c.TierID, true))
		if err != nil {
			return err
		}
		if pts <= 0 {
			return nil
		}

		c.PointsBalance += pts
		if err := r.UpdateCustomer(tenantID, c); err != nil {
			return apperr.Internal(err)
		}
		if err := r.CreatePointsTx(tenantID, &PointsTransaction{
			TenantID: tenantID, CustomerID: customerID, StoreID: storeID, Type: TxEarn,
			Amount: pts, BalanceAfter: c.PointsBalance,
			RefType: refType, RefID: refID, OperatorID: optionalID(operatorID),
		}); err != nil {
			return apperr.Internal(err)
		}
		earned = pts
		return nil
	})
	if err != nil {
		return 0, asAppErr(err)
	}
	return earned, nil
}

// tierFor returns the customer's tier; with fallbackFirst it falls back to
// the first tier when the customer's tier is unknown.
func tierFor(tiers []MembershipTier, tierID int64, fallbackFirst bool) *MembershipTier {
	for i := range tiers {
		if tiers[i].ID == tierID {
			return &tiers[i]
		}
	}
	if fallbackFirst && len(tiers) > 0 {
		return &tiers[0]
	}
	return nil
}

func (s *Service) pointsForAmount(tenantID, storeID int64, amountPaid int64, tier *MembershipTier) (int64, error) {
	rule := pointsRule{perYuan: 1, byTierRate: true}
	if s.settings != nil {
		settings, err := s.settings.GetAll(tenantID, storeID)
		if err != nil {
			return 0, apperr.Internal(err)
		}
		rule = parsePointsRule(settings["points.rule"], rule)
	}

	rate := rule.perYuan
	if rule.byTierRate && tier != nil {
		rate *= tier.PointsRate
	}
	return int64(math.Floor(float64(amountPaid) / 100.0 * rate)), nil
}

type pointsRule struct {
	perYuan    float64
	byTierRate bool
}

func parsePointsRule(value interface{}, fallback pointsRule) pointsRule {
	obj, ok := value.(map[string]interface{})
	if !ok {
		return fallback
	}
	if perYuan, ok := numericSetting(obj["per_yuan"]); ok {
		fallback.perYuan = perYuan
	}
	if byTierRate, ok := obj["by_tier_rate"].(bool); ok {
		fallback.byTierRate = byTierRate
	}
	return fallback
}

func numericSetting(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case float64:
		return v, true
	default:
		return 0, false
	}
}

// CheckTierUpgrade checks if total_spend qualifies for a higher tier.
// Returns (upgraded bool, new tier code string).
func (s *Service) CheckTierUpgrade(tenantID, customerID int64, totalSpend int64) (bool, string) {
	var upgraded bool
	var code string
	_ = s.repo.WithTx(func(r Repository) error {
		c, err := r.FindCustomerForUpdate(tenantID, customerID)
		if err != nil {
			return err
		}
		c.TotalSpend = totalSpend
		upgraded, code, err = upgradeTier(r, tenantID, c)
		return err
	})
	return upgraded, code
}

// upgradeTier moves c to the highest tier its TotalSpend qualifies for and
// saves it. Tiers are never downgraded (member.allow_downgrade=false).
func upgradeTier(r Repository, tenantID int64, c *Customer) (bool, string, error) {
	tiers, err := r.GetTiers(tenantID)
	if err != nil {
		return false, "", err
	}
	var bestTier *MembershipTier
	for i := range tiers {
		if c.TotalSpend >= tiers[i].MinTotalSpend {
			bestTier = &tiers[i]
		}
	}
	if bestTier == nil || bestTier.ID <= c.TierID {
		return false, "", nil
	}
	c.TierID = bestTier.ID
	if err := r.UpdateCustomer(tenantID, c); err != nil {
		return false, "", err
	}
	return true, bestTier.Code, nil
}

// ApplyPaidSpend increases total spend after a paid settlement and upgrades tier when eligible.
func (s *Service) ApplyPaidSpend(tenantID, customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) error {
	return asAppErr(s.repo.WithTx(func(r Repository) error {
		c, err := r.FindCustomerForUpdate(tenantID, customerID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return apperr.Internal(err)
		}
		c.TotalSpend += amountPaid
		if err := r.UpdateCustomer(tenantID, c); err != nil {
			return apperr.Internal(err)
		}
		if _, _, err := upgradeTier(r, tenantID, c); err != nil {
			return apperr.Internal(err)
		}
		return nil
	}))
}

// ReverseSettlement reverses coarse member totals for a refunded settlement.
func (s *Service) ReverseSettlement(tenantID, customerID, amountPaid, storeID, operatorID int64, refID int64) error {
	return asAppErr(s.repo.WithTx(func(r Repository) error {
		c, err := r.FindCustomerForUpdate(tenantID, customerID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return apperr.Internal(err)
		}
		if c.TotalSpend >= amountPaid {
			c.TotalSpend -= amountPaid
		}

		tiers, err := r.GetTiers(tenantID)
		if err != nil {
			return apperr.Internal(err)
		}
		pointsToReverse, err := s.pointsForAmount(tenantID, storeID, amountPaid, tierFor(tiers, c.TierID, false))
		if err != nil {
			return err
		}
		if pointsToReverse > c.PointsBalance {
			pointsToReverse = c.PointsBalance
		}
		if pointsToReverse > 0 {
			c.PointsBalance -= pointsToReverse
		}

		if err := r.UpdateCustomer(tenantID, c); err != nil {
			return apperr.Internal(err)
		}
		if pointsToReverse <= 0 {
			return nil
		}
		if err := r.CreatePointsTx(tenantID, &PointsTransaction{
			TenantID: tenantID, CustomerID: customerID, StoreID: storeID, Type: TxAdjust,
			Amount: -pointsToReverse, BalanceAfter: c.PointsBalance,
			RefType: "settlement", RefID: refID, OperatorID: optionalID(operatorID),
			Remark: "退款扣回积分",
		}); err != nil {
			return apperr.Internal(err)
		}
		return nil
	}))
}

// GetCustomer returns a customer by ID.
func (s *Service) GetCustomer(tenantID, id int64) (*Customer, error) {
	c, err := s.repo.FindCustomerByID(tenantID, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.NotFound("会员不存在")
		}
		return nil, apperr.Internal(err)
	}
	return c, nil
}

// ListCustomers returns a paginated list of customers.
func (s *Service) ListCustomers(tenantID, storeID int64, keyword string, page, pageSize int) ([]Customer, int64, error) {
	return s.repo.ListCustomers(tenantID, storeID, keyword, page, pageSize)
}
