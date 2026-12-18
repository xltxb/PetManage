package wx

import (
	"strings"

	"pawprint/backend/internal/module/member"
	"pawprint/backend/internal/pkg/apperr"
)

const (
	pageSizeDefault = 20
	pageSizeMax     = 50
)

// pageWindow turns page (from 1) and size into limit and offset.
func pageWindow(page, size int) (int, int) {
	if size <= 0 {
		size = pageSizeDefault
	}
	if size > pageSizeMax {
		size = pageSizeMax
	}
	if page < 1 {
		page = 1
	}
	return size, (page - 1) * size
}

// maskPhone shows a real phone as 138****5678; the placeholder phone of a
// customer who signed up in the mini-program ("wx" + openid) is hidden.
func maskPhone(phone string) string {
	if phone == "" || strings.HasPrefix(phone, "wx") {
		return ""
	}
	if len(phone) < 7 {
		return phone
	}
	return phone[:3] + strings.Repeat("*", len(phone)-7) + phone[len(phone)-4:]
}

func publicTier(t *member.MembershipTier) *Tier {
	if t == nil {
		return nil
	}
	return &Tier{Name: t.Name, DiscountRate: t.DiscountRate, MinTotalSpend: t.MinTotalSpend}
}

// Me returns the customer's membership card: tier, the next tier to reach,
// stored value, points and total spend.
func (s *Service) Me(appID string, who CustomerIdentity) (*Me, error) {
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return nil, err
	}
	c, err := s.repo.FindCustomer(tenantID, who.CustomerID)
	if err != nil {
		return nil, apperr.Unauthorized("无效的小程序登录态")
	}
	tiers, err := s.repo.ListTiers(tenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	me := &Me{
		Name:          c.Name,
		Phone:         maskPhone(c.Phone),
		WalletBalance: c.WalletBalance,
		PointsBalance: c.PointsBalance,
		TotalSpend:    c.TotalSpend,
	}
	// tiers is sorted by threshold; the next tier is the first one above
	// the customer's own.
	var current *member.MembershipTier
	for i := range tiers {
		if tiers[i].ID == c.TierID {
			current = &tiers[i]
		}
	}
	me.Tier = publicTier(current)
	for i := range tiers {
		t := &tiers[i]
		above := current == nil || t.MinTotalSpend > current.MinTotalSpend
		if above && t.ID != c.TierID {
			me.NextTier = publicTier(t)
			break
		}
	}
	return me, nil
}

// Ledger pages the customer's stored-value ("wallet") or points changes.
func (s *Service) Ledger(appID string, who CustomerIdentity, kind string, page, size int) ([]LedgerEntry, error) {
	if kind != "wallet" && kind != "points" {
		return nil, apperr.BadRequest("无效的明细类型")
	}
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return nil, err
	}
	limit, offset := pageWindow(page, size)
	list, err := s.repo.ListLedger(tenantID, who.CustomerID, kind, limit, offset)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if list == nil {
		list = []LedgerEntry{}
	}
	return list, nil
}

// Orders pages the customer's paid and refunded settlements.
func (s *Service) Orders(appID string, who CustomerIdentity, page, size int) ([]Order, error) {
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return nil, err
	}
	limit, offset := pageWindow(page, size)
	list, err := s.repo.ListOrders(tenantID, who.CustomerID, limit, offset)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if list == nil {
		list = []Order{}
	}
	return list, nil
}
