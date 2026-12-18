package wx

import (
	"testing"

	"pawprint/backend/internal/module/member"
	"pawprint/backend/internal/pkg/errcode"
)

func TestMaskPhone(t *testing.T) {
	for in, want := range map[string]string{
		"13812345678":  "138****5678",
		"wxo6abc":      "",
		"":             "",
		"021-66880088": "021*****0088",
	} {
		if got := maskPhone(in); got != want {
			t.Errorf("maskPhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMeShowsTierProgress(t *testing.T) {
	repo := newFakeRepo()
	repo.tiers = []member.MembershipTier{
		{ID: 10, TenantID: 1, Name: "普通会员", MinTotalSpend: 0, DiscountRate: 100},
		{ID: 11, TenantID: 1, Name: "银卡", MinTotalSpend: 100000, DiscountRate: 95},
		{ID: 12, TenantID: 1, Name: "金卡", MinTotalSpend: 300000, DiscountRate: 90},
		{ID: 20, TenantID: 2, Name: "别家黑卡", MinTotalSpend: 1, DiscountRate: 50},
	}
	c := &member.Customer{ID: 1, TenantID: 1, Name: "王女士", Phone: "13812345678", TierID: 11,
		WalletBalance: 50000, PointsBalance: 320, TotalSpend: 180000}
	repo.customers = []*member.Customer{c}
	repo.strict = true
	svc := NewService(repo, nil, WithIntegrations(fakeIntegrations{}))

	if _, err := svc.Me("wxB", me); errCode(err) != errcode.Unauthenticated {
		t.Fatalf("another tenant's AppID: %v", err)
	}
	got, err := svc.Me("wxA", me)
	if err != nil {
		t.Fatal(err)
	}
	if got.Phone != "138****5678" || got.Tier.Name != "银卡" || got.NextTier.Name != "金卡" ||
		got.NextTier.MinTotalSpend != 300000 || got.WalletBalance != 50000 || got.PointsBalance != 320 {
		t.Fatalf("me: %+v tier=%+v next=%+v", got, got.Tier, got.NextTier)
	}

	// At the top tier there is nothing next.
	c.TierID = 12
	if got, _ := svc.Me("wxA", me); got.Tier.Name != "金卡" || got.NextTier != nil {
		t.Fatalf("top tier: %+v %+v", got.Tier, got.NextTier)
	}

	// A customer who only signed up in the mini-program has no phone shown.
	c.Phone = "wxopenid-123"
	if got, _ := svc.Me("wxA", me); got.Phone != "" {
		t.Fatalf("placeholder phone shown: %q", got.Phone)
	}

	// A token for a customer that is gone.
	if _, err := svc.Me("wxA", CustomerIdentity{TenantID: 1, CustomerID: 99}); errCode(err) != errcode.Unauthenticated {
		t.Fatalf("missing customer: %v", err)
	}
}

func TestLedgerAndOrdersArePagedForTheCustomer(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo, nil, WithIntegrations(fakeIntegrations{}))

	if _, err := svc.Ledger("wxA", me, "coupons", 1, 20); errCode(err) != errcode.BadRequest {
		t.Fatalf("bad kind: %v", err)
	}
	if _, err := svc.Ledger("wxB", me, "wallet", 1, 20); errCode(err) != errcode.Unauthenticated {
		t.Fatalf("another tenant's AppID: %v", err)
	}
	list, err := svc.Ledger("wxA", me, "points", 3, 10)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("ledger: %v %v", list, err)
	}
	if want := []interface{}{int64(1), int64(1), "points", 10, 20}; !equalCall(repo.ledgerCall, want) {
		t.Fatalf("ledger call %v, want %v", repo.ledgerCall, want)
	}
	// Page size is capped; bad paging falls back to the first page.
	if _, err := svc.Orders("wxA", me, 0, 500); err != nil {
		t.Fatal(err)
	}
	if want := []interface{}{int64(1), int64(1), 50, 0}; !equalCall(repo.ordersCall, want) {
		t.Fatalf("orders call %v, want %v", repo.ordersCall, want)
	}
}

func equalCall(a, b []interface{}) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
