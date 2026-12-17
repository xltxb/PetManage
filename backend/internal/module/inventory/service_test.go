package inventory

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/pkg/apperr"
)

type mockRepo struct {
	inventory    map[int64]*InventoryItem
	transactions []StockTransaction
	nextTxID     int64
	findErr      error
	updateErr    error
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		inventory: make(map[int64]*InventoryItem),
		nextTxID:  1,
	}
}

// Rows are keyed by product ID; a row of another tenant or store is not found.
func (m *mockRepo) GetInventory(tenantID, storeID, productID int64) (*InventoryItem, error) {
	inv, ok := m.inventory[productID]
	if !ok || inv.TenantID != tenantID || inv.StoreID != storeID {
		return nil, gorm.ErrRecordNotFound
	}
	return inv, m.findErr
}
func (m *mockRepo) GetInventoryForUpdate(tenantID, storeID, productID int64) (*InventoryItem, error) {
	return m.GetInventory(tenantID, storeID, productID)
}
func (m *mockRepo) UpdateInventory(tenantID int64, inv *InventoryItem) error {
	if cur, ok := m.inventory[inv.ProductID]; !ok || cur.TenantID != tenantID {
		return nil
	}
	m.inventory[inv.ProductID] = inv
	return m.updateErr
}
func (m *mockRepo) CreateTransaction(tenantID int64, tx *StockTransaction) error {
	tx.TenantID = tenantID
	tx.ID = m.nextTxID
	m.nextTxID++
	m.transactions = append(m.transactions, *tx)
	return nil
}
func (m *mockRepo) CheckSafetyStock(tenantID, storeID int64) ([]InventoryAlert, error) {
	return nil, nil
}
func (m *mockRepo) WithTx(fn func(Repository) error) error { return fn(m) }
func (m *mockRepo) ListStock(tenantID, storeID int64) ([]ProductStock, error) {
	return nil, nil
}

type fakeNotifier struct {
	sent []notification.SendRequest
}

func (f *fakeNotifier) Send(req notification.SendRequest) error {
	f.sent = append(f.sent, req)
	return nil
}

type fakeSettingsProvider struct {
	settings map[string]interface{}
	err      error
	// tenantID, when non-zero, is the only tenant the settings belong to.
	tenantID int64
}

func (f fakeSettingsProvider) GetAll(tenantID, storeID int64) (map[string]interface{}, error) {
	if f.tenantID != 0 && f.tenantID != tenantID {
		return map[string]interface{}{}, f.err
	}
	return f.settings, f.err
}

func TestSaleOut(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 6, SafetyStock: 8}
	svc := NewService(repo)

	err := svc.SaleOut(1, 1, 1, 2, 3, "sale", 100)
	if err != nil {
		t.Fatalf("SaleOut() error: %v", err)
	}
	if repo.inventory[1].Quantity != 4 {
		t.Errorf("Quantity = %d, want 4", repo.inventory[1].Quantity)
	}
	// Check transaction created
	if len(repo.transactions) != 1 {
		t.Fatalf("transactions count = %d, want 1", len(repo.transactions))
	}
	tx := repo.transactions[0]
	if tx.Type != "sale_out" || tx.Quantity != -2 || tx.BalanceAfter != 4 {
		t.Errorf("tx: type=%s qty=%d bal=%d", tx.Type, tx.Quantity, tx.BalanceAfter)
	}
}

func TestSaleOutInsufficientStock(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 4, SafetyStock: 8}
	svc := NewService(repo)

	err := svc.SaleOut(1, 1, 1, 10, 3, "sale", 100)
	if err == nil {
		t.Fatal("expected insufficient stock error")
	}
	if repo.inventory[1].Quantity != 4 {
		t.Errorf("Quantity should not change on error, got %d", repo.inventory[1].Quantity)
	}
}

func TestSaleOutAllowsNegativeStockWhenConfigured(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 4, SafetyStock: 8}
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{"inventory.allow_negative": true},
	}))

	err := svc.SaleOut(1, 1, 1, 10, 3, "sale", 100)
	if err != nil {
		t.Fatalf("SaleOut() error: %v", err)
	}
	if repo.inventory[1].Quantity != -6 {
		t.Fatalf("Quantity = %d, want -6", repo.inventory[1].Quantity)
	}
	if len(repo.transactions) != 1 {
		t.Fatalf("transactions count = %d, want 1", len(repo.transactions))
	}
	if repo.transactions[0].BalanceAfter != -6 {
		t.Fatalf("BalanceAfter = %d, want -6", repo.transactions[0].BalanceAfter)
	}
}

func TestSaleOutTriggersSafetyAlert(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 8, SafetyStock: 10}
	svc := NewService(repo)

	err := svc.SaleOut(1, 1, 1, 2, 3, "sale", 100)
	if err != nil {
		t.Fatalf("SaleOut() error: %v", err)
	}
	if !repo.inventory[1].HasAlert {
		t.Error("expected safety stock alert triggered (6 <= 10)")
	}
}

func TestSaleOutCreatesStockLowNotification(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{ID: 1, TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 6, SafetyStock: 8}
	notifier := &fakeNotifier{}
	svc := NewService(repo, WithNotifier(notifier))

	err := svc.SaleOut(1, 1, 1, 2, 3, "sale", 100)
	if err != nil {
		t.Fatalf("SaleOut() error: %v", err)
	}
	if len(notifier.sent) != 1 {
		t.Fatalf("notifications count = %d, want 1", len(notifier.sent))
	}
	if notifier.sent[0].TemplateCode != "stock_low" || notifier.sent[0].Channel != notification.ChannelInApp {
		t.Fatalf("notification = %#v", notifier.sent[0])
	}
}

func TestPurchaseIn(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 4, SafetyStock: 8}
	svc := NewService(repo)

	err := svc.PurchaseIn(1, 1, 1, 20, 8, "purchase", 200)
	if err != nil {
		t.Fatalf("PurchaseIn() error: %v", err)
	}
	if repo.inventory[1].Quantity != 24 {
		t.Errorf("Quantity = %d, want 24", repo.inventory[1].Quantity)
	}
	tx := repo.transactions[0]
	if tx.Type != "purchase_in" || tx.Quantity != 20 {
		t.Errorf("tx type=%s qty=%d", tx.Type, tx.Quantity)
	}
}

func TestAdjustInventory(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 10, SafetyStock: 5}
	svc := NewService(repo)

	err := svc.Adjust(1, 1, 1, -3, 3, "盘点调整")
	if err != nil {
		t.Fatalf("Adjust() error: %v", err)
	}
	if repo.inventory[1].Quantity != 7 {
		t.Errorf("Quantity = %d, want 7", repo.inventory[1].Quantity)
	}
}

func TestAdjustInventoryRequiresReason(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 10}
	svc := NewService(repo)

	err := svc.Adjust(1, 1, 1, -3, 3, "")
	if err == nil {
		t.Fatal("expected error for adjust without reason")
	}
}

func TestSaleOutSetsTenantOnTransactionAndNotification(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{ID: 1, TenantID: 3, StoreID: 1, ProductID: 1, Quantity: 6, SafetyStock: 8}
	notifier := &fakeNotifier{}
	svc := NewService(repo, WithNotifier(notifier))

	if err := svc.SaleOut(3, 1, 1, 2, 3, "sale", 100); err != nil {
		t.Fatalf("SaleOut() error: %v", err)
	}
	if len(repo.transactions) != 1 || repo.transactions[0].TenantID != 3 {
		t.Fatalf("transactions = %#v, want tenant 3", repo.transactions)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].TenantID != 3 {
		t.Fatalf("notification = %#v, want tenant 3", notifier.sent)
	}
}

func TestInventoryOpsRejectOtherTenant(t *testing.T) {
	cases := map[string]func(*Service) error{
		"sale out":    func(s *Service) error { return s.SaleOut(2, 1, 1, 1, 3, "sale", 100) },
		"purchase in": func(s *Service) error { return s.PurchaseIn(2, 1, 1, 5, 3, "purchase", 200) },
		"reverse":     func(s *Service) error { return s.ReverseSaleOut(2, 1, 1, 1, 3, "settlement_refund", 100) },
		"adjust":      func(s *Service) error { return s.Adjust(2, 1, 1, -1, 3, "盘点") },
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepo()
			repo.inventory[1] = &InventoryItem{ID: 1, TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 10}
			err := op(NewService(repo))
			var appErr *apperr.AppError
			if !errors.As(err, &appErr) || appErr.Message != "库存记录不存在" {
				t.Fatalf("err = %v, want 库存记录不存在", err)
			}
			if repo.inventory[1].Quantity != 10 || len(repo.transactions) != 0 {
				t.Fatalf("another tenant's stock changed: %#v", repo.inventory[1])
			}
		})
	}
}

func TestSaleOutReadsSettingsOfOwnTenant(t *testing.T) {
	repo := newMockRepo()
	repo.inventory[1] = &InventoryItem{TenantID: 1, StoreID: 1, ProductID: 1, Quantity: 4}
	// Tenant 2 allows negative stock; tenant 1 does not.
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{"inventory.allow_negative": true},
		tenantID: 2,
	}))
	if err := svc.SaleOut(1, 1, 1, 10, 3, "sale", 100); err == nil {
		t.Fatal("tenant 1 must not use tenant 2's allow_negative setting")
	}
}
