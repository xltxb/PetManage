package member

import (
	"errors"
	"net/http"
	"testing"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
)

type mockRepo struct {
	customers  map[int64]*Customer
	tiers      []MembershipTier
	txLogs     []WalletTransaction
	ptsLogs    []PointsTransaction
	nextCustID int64
	findErr    error
	createErr  error
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		customers:  make(map[int64]*Customer),
		nextCustID: 1,
		tiers: []MembershipTier{
			{ID: 1, TenantID: 1, Code: "normal", Name: "普通会员", MinTotalSpend: 0, DiscountRate: 100, PointsRate: 1.0, Sort: 0},
			{ID: 2, TenantID: 1, Code: "silver", Name: "银卡会员", MinTotalSpend: 200000, DiscountRate: 98, PointsRate: 1.0, Sort: 1},
			{ID: 3, TenantID: 1, Code: "gold", Name: "金卡会员", MinTotalSpend: 800000, DiscountRate: 95, PointsRate: 1.5, Sort: 2},
			{ID: 4, TenantID: 1, Code: "diamond", Name: "黑钻会员", MinTotalSpend: 2000000, DiscountRate: 90, PointsRate: 2.0, Sort: 3},
		},
	}
}

func (m *mockRepo) FindCustomerByID(tenantID, id int64) (*Customer, error) {
	c, ok := m.customers[id]
	if !ok || c.TenantID != tenantID {
		return nil, gorm.ErrRecordNotFound
	}
	return c, m.findErr
}
func (m *mockRepo) FindCustomerForUpdate(tenantID, id int64) (*Customer, error) {
	return m.FindCustomerByID(tenantID, id)
}
func (m *mockRepo) WithTx(fn func(Repository) error) error { return fn(m) }
func (m *mockRepo) UpdateCustomer(tenantID int64, c *Customer) error {
	if existing, ok := m.customers[c.ID]; ok && existing.TenantID == tenantID {
		m.customers[c.ID] = c
	}
	return nil
}
func (m *mockRepo) CreateWalletTx(tenantID int64, tx *WalletTransaction) error {
	tx.TenantID = tenantID
	m.txLogs = append(m.txLogs, *tx)
	return nil
}
func (m *mockRepo) CreatePointsTx(tenantID int64, tx *PointsTransaction) error {
	tx.TenantID = tenantID
	m.ptsLogs = append(m.ptsLogs, *tx)
	return nil
}
func (m *mockRepo) GetTiers(tenantID int64) ([]MembershipTier, error) {
	var out []MembershipTier
	for _, t := range m.tiers {
		if t.TenantID == tenantID {
			out = append(out, t)
		}
	}
	return out, nil
}
func (m *mockRepo) ListCustomers(tenantID, storeID int64, keyword string, page, pageSize int) ([]Customer, int64, error) {
	var out []Customer
	for _, c := range m.customers {
		if c.TenantID == tenantID {
			out = append(out, *c)
		}
	}
	return out, int64(len(out)), nil
}

type fakeSettingsProvider struct {
	settings map[string]interface{}
	err      error
}

func (f fakeSettingsProvider) GetAll(tenantID, storeID int64) (map[string]interface{}, error) {
	return f.settings, f.err
}

// --- Wallet Tests ---

func TestRecharge(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, Name: "刘思远", WalletBalance: 0, TierID: 2}
	svc := NewService(repo)

	err := svc.Recharge(1, 1, 50000, 1, 3, "现金充值")
	if err != nil {
		t.Fatalf("Recharge() error: %v", err)
	}
	if repo.customers[1].WalletBalance != 50000 {
		t.Errorf("WalletBalance = %d, want 50000", repo.customers[1].WalletBalance)
	}
	if len(repo.txLogs) != 1 || repo.txLogs[0].Type != "recharge" {
		t.Errorf("wallet tx not created correctly")
	}
	if repo.txLogs[0].BalanceAfter != 50000 {
		t.Errorf("BalanceAfter = %d, want 50000", repo.txLogs[0].BalanceAfter)
	}
}

func TestWalletConsume(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 50000, TierID: 2}
	svc := NewService(repo)

	err := svc.WalletConsume(1, 1, 26800, 1, 3, "消费")
	if err != nil {
		t.Fatalf("WalletConsume() error: %v", err)
	}
	if repo.customers[1].WalletBalance != 23200 {
		t.Errorf("WalletBalance = %d, want 23200", repo.customers[1].WalletBalance)
	}
}

func TestWalletConsumeInsufficient(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 10000, TierID: 2}
	svc := NewService(repo)

	err := svc.WalletConsume(1, 1, 26800, 1, 3, "消费")
	if err == nil {
		t.Fatal("expected insufficient wallet error")
	}
}

func TestWalletAdjustRequiresReason(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 50000}
	svc := NewService(repo)

	err := svc.WalletAdjust(1, 1, 10000, 1, 3, "")
	if err == nil {
		t.Fatal("expected error for adjust without reason")
	}
}

// --- Points Tests ---

func TestEarnPoints(t *testing.T) {
	repo := newMockRepo()
	// Gold tier: points_rate = 1.5
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, PointsBalance: 0, TierID: 3, TotalSpend: 800000}
	svc := NewService(repo)

	pts, err := svc.EarnPoints(1, 1, 20000, 1, 3, "settlement", 100)
	if err != nil {
		t.Fatalf("EarnPoints() error: %v", err)
	}
	// 20000/100 = 200 yuan * 1.5 = 300 points
	if pts != 300 {
		t.Errorf("points earned = %d, want 300", pts)
	}
	if repo.customers[1].PointsBalance != 300 {
		t.Errorf("PointsBalance = %d, want 300", repo.customers[1].PointsBalance)
	}
}

func TestEarnPointsUsesConfiguredPointsRule(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, PointsBalance: 0, TierID: 3, TotalSpend: 800000}
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{
			"points.rule": map[string]interface{}{
				"per_yuan":      float64(2),
				"by_tier_rate":  false,
				"recharge_earn": false,
			},
		},
	}))

	pts, err := svc.EarnPoints(1, 1, 20000, 1, 3, "settlement", 100)
	if err != nil {
		t.Fatalf("EarnPoints() error: %v", err)
	}
	if pts != 400 {
		t.Fatalf("points earned = %d, want 400", pts)
	}
	if repo.customers[1].PointsBalance != 400 {
		t.Fatalf("PointsBalance = %d, want 400", repo.customers[1].PointsBalance)
	}
}

func TestReverseSettlementDeductsEarnedPoints(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, PointsBalance: 300, TierID: 3, TotalSpend: 820000}
	svc := NewService(repo)

	err := svc.ReverseSettlement(1, 1, 20000, 1, 9, 100)
	if err != nil {
		t.Fatalf("ReverseSettlement() error: %v", err)
	}
	if repo.customers[1].TotalSpend != 800000 {
		t.Fatalf("TotalSpend = %d, want 800000", repo.customers[1].TotalSpend)
	}
	if repo.customers[1].PointsBalance != 0 {
		t.Fatalf("PointsBalance = %d, want 0", repo.customers[1].PointsBalance)
	}
	if len(repo.ptsLogs) != 1 {
		t.Fatalf("points tx count = %d, want 1", len(repo.ptsLogs))
	}
	if repo.ptsLogs[0].Type != TxAdjust || repo.ptsLogs[0].Amount != -300 || repo.ptsLogs[0].BalanceAfter != 0 {
		t.Fatalf("points refund tx = %#v, want adjust -300 balance 0", repo.ptsLogs[0])
	}
}

func TestReverseSettlementUsesConfiguredPointsRule(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, PointsBalance: 400, TierID: 3, TotalSpend: 820000}
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{
			"points.rule": map[string]interface{}{
				"per_yuan":      float64(2),
				"by_tier_rate":  false,
				"recharge_earn": false,
			},
		},
	}))

	err := svc.ReverseSettlement(1, 1, 20000, 1, 9, 100)
	if err != nil {
		t.Fatalf("ReverseSettlement() error: %v", err)
	}
	if repo.customers[1].PointsBalance != 0 {
		t.Fatalf("PointsBalance = %d, want 0", repo.customers[1].PointsBalance)
	}
	if len(repo.ptsLogs) != 1 {
		t.Fatalf("points tx count = %d, want 1", len(repo.ptsLogs))
	}
	if repo.ptsLogs[0].Amount != -400 {
		t.Fatalf("points refund amount = %d, want -400", repo.ptsLogs[0].Amount)
	}
}

// --- Tier Upgrade Tests ---

func TestTierUpgrade(t *testing.T) {
	repo := newMockRepo()
	// total_spend close to gold threshold (800000)
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, TierID: 2, TotalSpend: 790000, WalletBalance: 100000}
	svc := NewService(repo)

	// After adding 20000, total_spend = 810000 > 800000 → gold
	upgraded, newTier := svc.CheckTierUpgrade(1, 1, 810000)
	if !upgraded {
		t.Fatal("expected tier upgrade")
	}
	if newTier != "gold" {
		t.Errorf("newTier = %q, want gold", newTier)
	}
}

func TestNoDowngrade(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, TierID: 3, TotalSpend: 900000} // already gold
	svc := NewService(repo)

	// Total spend stays below diamond threshold — stays gold
	upgraded, _ := svc.CheckTierUpgrade(1, 1, 900000)
	if upgraded {
		t.Error("should not upgrade (already at highest for spend)")
	}
}

func TestRechargeRejectsNonPositiveAmount(t *testing.T) {
	for _, amount := range []int64{0, -10000} {
		repo := newMockRepo()
		repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 20000, TierID: 2}
		svc := NewService(repo)

		if err := svc.Recharge(1, 1, amount, 1, 3, ""); err == nil {
			t.Fatalf("Recharge(%d) should fail", amount)
		}
		if repo.customers[1].WalletBalance != 20000 {
			t.Fatalf("Recharge(%d) changed balance to %d", amount, repo.customers[1].WalletBalance)
		}
	}
}

func TestWalletConsumeRejectsNegativeAmount(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 20000, TierID: 2}
	svc := NewService(repo)

	if err := svc.WalletConsume(1, 1, -5000, 1, 3, "负数消费"); err == nil {
		t.Fatal("negative consume should fail")
	}
	if repo.customers[1].WalletBalance != 20000 {
		t.Fatalf("balance = %d, want 20000", repo.customers[1].WalletBalance)
	}
}

func TestWalletRefundCreditsWalletWithLedgerEntry(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 5000, TierID: 2}
	svc := NewService(repo)

	if err := svc.WalletRefund(1, 1, 20000, 1, 9, 100, "退款"); err != nil {
		t.Fatalf("WalletRefund error = %v", err)
	}
	if got := repo.customers[1].WalletBalance; got != 25000 {
		t.Fatalf("balance = %d, want 25000", got)
	}
	if len(repo.txLogs) != 1 {
		t.Fatalf("wallet txs = %d, want 1", len(repo.txLogs))
	}
	tx := repo.txLogs[0]
	if tx.Type != TxRefund || tx.Amount != 20000 || tx.BalanceAfter != 25000 || tx.RefType != "settlement" || tx.RefID != 100 {
		t.Fatalf("wallet tx = %#v", tx)
	}
}

func TestWalletAdjustCannotGoNegative(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 5000, TierID: 2}
	svc := NewService(repo)

	if err := svc.WalletAdjust(1, 1, -6000, 1, 3, "盘点"); err == nil {
		t.Fatal("adjust below zero should fail")
	}
	if repo.customers[1].WalletBalance != 5000 || len(repo.txLogs) != 0 {
		t.Fatalf("balance = %d, txs = %d", repo.customers[1].WalletBalance, len(repo.txLogs))
	}
}

func TestEarnPointsWithNoTiersDoesNotPanic(t *testing.T) {
	repo := newMockRepo()
	repo.tiers = nil
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, TierID: 2}
	svc := NewService(repo)

	if _, err := svc.EarnPoints(1, 1, 20000, 1, 3, "settlement", 100); err != nil {
		t.Fatalf("EarnPoints error = %v", err)
	}
}

// --- Tenant isolation tests ---

type recordingSettingsProvider struct {
	tenantID, storeID int64
}

func (r *recordingSettingsProvider) GetAll(tenantID, storeID int64) (map[string]interface{}, error) {
	r.tenantID, r.storeID = tenantID, storeID
	return map[string]interface{}{}, nil
}

func TestOtherTenantCustomerIsNotFound(t *testing.T) {
	repo := newMockRepo()
	repo.customers[7] = &Customer{ID: 7, TenantID: 2, WalletBalance: 50000, PointsBalance: 100, TierID: 2}
	svc := NewService(repo)

	_, err := svc.GetCustomer(1, 7)
	var ae *apperr.AppError
	if !errors.As(err, &ae) || ae.HTTPStatus != http.StatusNotFound {
		t.Fatalf("GetCustomer across tenants err = %v, want not found", err)
	}
	_, errMissing := svc.GetCustomer(1, 999)
	if errMissing == nil || errMissing.Error() != err.Error() {
		t.Fatalf("other tenant's customer must look like a missing one: %v vs %v", err, errMissing)
	}

	for name, call := range map[string]func() error{
		"Recharge":      func() error { return svc.Recharge(1, 7, 1000, 1, 3, "") },
		"WalletConsume": func() error { return svc.WalletConsume(1, 7, 1000, 1, 3, "") },
		"WalletRefund":  func() error { return svc.WalletRefund(1, 7, 1000, 1, 3, 100, "") },
		"WalletAdjust":  func() error { return svc.WalletAdjust(1, 7, 1000, 1, 3, "盘点") },
	} {
		err := call()
		if !errors.As(err, &ae) || ae.HTTPStatus != http.StatusNotFound {
			t.Fatalf("%s across tenants err = %v, want not found", name, err)
		}
	}

	if pts, err := svc.EarnPoints(1, 7, 20000, 1, 3, "settlement", 100); err != nil || pts != 0 {
		t.Fatalf("EarnPoints across tenants = %d, %v; want silent skip", pts, err)
	}
	if err := svc.ApplyPaidSpend(1, 7, 20000, 1, 3, "settlement", 100); err != nil {
		t.Fatalf("ApplyPaidSpend across tenants err = %v", err)
	}
	if err := svc.ReverseSettlement(1, 7, 20000, 1, 3, 100); err != nil {
		t.Fatalf("ReverseSettlement across tenants err = %v", err)
	}
	if upgraded, _ := svc.CheckTierUpgrade(1, 7, 99999999); upgraded {
		t.Fatal("CheckTierUpgrade must not touch another tenant's customer")
	}

	c := repo.customers[7]
	if c.WalletBalance != 50000 || c.PointsBalance != 100 || c.TotalSpend != 0 || c.TierID != 2 {
		t.Fatalf("other tenant's customer changed: %#v", c)
	}
	if len(repo.txLogs) != 0 || len(repo.ptsLogs) != 0 {
		t.Fatalf("ledger rows written across tenants: wallet=%d points=%d", len(repo.txLogs), len(repo.ptsLogs))
	}

	list, total, err := svc.ListCustomers(1, 0, "", 1, 20)
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("ListCustomers(tenant 1) = %v, %d, %v; want empty", list, total, err)
	}
}

func TestTierUpgradeUsesOwnTenantTiers(t *testing.T) {
	repo := newMockRepo()
	repo.tiers = append(repo.tiers,
		MembershipTier{ID: 11, TenantID: 2, Code: "t2-basic", MinTotalSpend: 0, PointsRate: 1, Sort: 0},
		MembershipTier{ID: 12, TenantID: 2, Code: "t2-vip", MinTotalSpend: 100000, PointsRate: 3, Sort: 1},
	)
	repo.customers[7] = &Customer{ID: 7, TenantID: 2, TierID: 11}
	svc := NewService(repo)

	// 900000 would be gold in tenant 1, but tenant 2 only has t2-vip.
	if err := svc.ApplyPaidSpend(2, 7, 900000, 1, 3, "settlement", 100); err != nil {
		t.Fatalf("ApplyPaidSpend error = %v", err)
	}
	if repo.customers[7].TierID != 12 {
		t.Fatalf("tier = %d, want tenant 2's t2-vip (12)", repo.customers[7].TierID)
	}

	pts, err := svc.EarnPoints(2, 7, 10000, 1, 3, "settlement", 100)
	if err != nil {
		t.Fatalf("EarnPoints error = %v", err)
	}
	if pts != 300 { // 100 yuan * tenant 2 vip rate 3
		t.Fatalf("points = %d, want 300", pts)
	}
	if len(repo.ptsLogs) != 1 || repo.ptsLogs[0].TenantID != 2 {
		t.Fatalf("points tx = %#v, want tenant 2", repo.ptsLogs)
	}
}

func TestLedgerRowsAndSettingsCarryTenant(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, TierID: 2}
	settings := &recordingSettingsProvider{}
	svc := NewService(repo, WithSettings(settings))

	if err := svc.Recharge(1, 1, 5000, 3, 9, ""); err != nil {
		t.Fatalf("Recharge error = %v", err)
	}
	if repo.txLogs[0].TenantID != 1 {
		t.Fatalf("wallet tx tenant = %d, want 1", repo.txLogs[0].TenantID)
	}
	if _, err := svc.EarnPoints(1, 1, 10000, 3, 9, "settlement", 1); err != nil {
		t.Fatalf("EarnPoints error = %v", err)
	}
	if settings.tenantID != 1 || settings.storeID != 3 {
		t.Fatalf("settings read for tenant %d store %d, want 1/3", settings.tenantID, settings.storeID)
	}
}
