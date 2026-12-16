package settlement

import (
	"errors"
	"testing"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

type mockRepo struct {
	settlements map[int64]*Settlement
	items       map[int64][]SettlementItem
	payments    []*Payment
	nextID      int64
	findErr     error
	createErr   error
	updateErr   error
}

func newMockRepo() *mockRepo {
	return &mockRepo{settlements: make(map[int64]*Settlement), items: make(map[int64][]SettlementItem), nextID: 100}
}

func (m *mockRepo) FindByID(id, storeID int64) (*Settlement, error) {
	s, ok := m.settlements[id]
	if !ok || (storeID > 0 && s.StoreID != storeID) {
		return nil, gorm.ErrRecordNotFound
	}
	return s, m.findErr
}
func (m *mockRepo) FindByIDForUpdate(id, storeID int64) (*Settlement, error) {
	return m.FindByID(id, storeID)
}
func (m *mockRepo) FindPayments(settlementID int64) ([]Payment, error) {
	var out []Payment
	for _, p := range m.payments {
		if p.SettlementID == settlementID {
			out = append(out, *p)
		}
	}
	return out, nil
}
func (m *mockRepo) Create(s *Settlement) error {
	s.ID = m.nextID
	m.nextID++
	m.settlements[s.ID] = s
	return m.createErr
}
func (m *mockRepo) Update(s *Settlement) error { m.settlements[s.ID] = s; return m.updateErr }
func (m *mockRepo) CreateItems(items []SettlementItem) error {
	if len(items) > 0 {
		m.items[items[0].SettlementID] = append(m.items[items[0].SettlementID], items...)
	}
	return nil
}
func (m *mockRepo) FindItems(settlementID int64) ([]SettlementItem, error) {
	return m.items[settlementID], nil
}
func (m *mockRepo) CreatePayment(p *Payment) error {
	m.payments = append(m.payments, p)
	return nil
}
func (m *mockRepo) CreateReceipt(storeID, settlementID, operatorID int64, content map[string]interface{}) error {
	return nil
}
func (m *mockRepo) ListByStore(storeID int64, status string, page, pageSize int) ([]Settlement, int64, error) {
	return nil, 0, nil
}

type fakeMemberEffects struct {
	walletRefund  int64
	walletAmount  int64
	pointsAmount  int64
	spendAmount   int64
	reverseAmount int64
}

func (f *fakeMemberEffects) WalletConsume(customerID, amount, storeID, operatorID int64, remark string) error {
	f.walletAmount = amount
	return nil
}

func (f *fakeMemberEffects) WalletRefund(customerID, amount, storeID, operatorID, settlementID int64, remark string) error {
	f.walletRefund += amount
	return nil
}

func (f *fakeMemberEffects) EarnPoints(customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) (int64, error) {
	f.pointsAmount = amountPaid
	return 268, nil
}

func (f *fakeMemberEffects) ApplyPaidSpend(customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) error {
	f.spendAmount = amountPaid
	return nil
}

func (f *fakeMemberEffects) ReverseSettlement(customerID, amountPaid, storeID, operatorID int64, refID int64) error {
	f.reverseAmount = amountPaid
	return nil
}

type fakeInventoryEffects struct {
	productID         int64
	quantity          int
	reversedProductID int64
	reversedQuantity  int
}

func (f *fakeInventoryEffects) SaleOut(storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error {
	f.productID = productID
	f.quantity = quantity
	return nil
}

func (f *fakeInventoryEffects) ReverseSaleOut(storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error {
	f.reversedProductID = productID
	f.reversedQuantity = quantity
	return nil
}

type fakePrintJobs struct {
	jobs []fakePrintJob
}

type fakePrintJob struct {
	StoreID    int64
	RefID      int64
	OperatorID int64
	Content    map[string]interface{}
}

func (f *fakePrintJobs) CreateReceipt(storeID, settlementID, operatorID int64, content map[string]interface{}) error {
	f.jobs = append(f.jobs, fakePrintJob{StoreID: storeID, RefID: settlementID, OperatorID: operatorID, Content: content})
	return nil
}

func TestCreateSettlement(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)

	req := CreateSettlementRequest{
		StoreID:    1,
		CustomerID: 1,
		BizType:    "service",
		Items: []SettlementItemRequest{
			{SourceType: "appointment", SourceID: 1, Name: "全套SPA", UnitPrice: 26800, Quantity: 1},
		},
	}
	s, err := svc.Create(req)
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if s.Status != StatusUnpaid {
		t.Errorf("Status = %q, want unpaid", s.Status)
	}
	if s.TotalAmount != 26800 {
		t.Errorf("TotalAmount = %d, want 26800", s.TotalAmount)
	}
}

func TestGenerateCodeDoesNotCollideInBurst(t *testing.T) {
	seen := make(map[string]bool, 2000)
	for i := 0; i < 2000; i++ {
		code := GenerateCode()
		if seen[code] {
			t.Fatalf("duplicate settlement code generated: %s", code)
		}
		seen[code] = true
	}
}

func TestPrintJobOperatorIDValueOmitsZero(t *testing.T) {
	if got := printJobOperatorIDValue(0); got != nil {
		t.Fatalf("operator id value for 0 = %#v, want nil", got)
	}
	value := printJobOperatorIDValue(9)
	ptr, ok := value.(*int64)
	if !ok || ptr == nil || *ptr != 9 {
		t.Fatalf("operator id value for 9 = %#v, want *int64(9)", value)
	}
}

func TestPaySettlement(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 26800, "cash", 3)
	if err != nil {
		t.Fatalf("Pay() error: %v", err)
	}
	if repo.settlements[1].Status != StatusPaid {
		t.Errorf("Status = %q, want paid", repo.settlements[1].Status)
	}
}

func TestPayWalletSettlementDeductsWalletInventoryAndAwardsPoints(t *testing.T) {
	customerID := int64(100)
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, CustomerID: &customerID, Status: StatusUnpaid, TotalAmount: 26800}
	repo.items[1] = []SettlementItem{{SettlementID: 1, SourceType: "product", SourceID: 10, Name: "犬粮", UnitPrice: 26800, Quantity: 1, Amount: 26800}}
	memberSvc := &fakeMemberEffects{}
	inventorySvc := &fakeInventoryEffects{}
	prints := &fakePrintJobs{}
	svc := NewService(repo, WithMemberEffects(memberSvc), WithInventoryEffects(inventorySvc), WithPrintJobs(prints))

	err := svc.Pay(1, 1, 26800, PayWallet, 9)
	if err != nil {
		t.Fatalf("Pay error = %v", err)
	}
	if memberSvc.walletAmount != 26800 || memberSvc.pointsAmount != 26800 || memberSvc.spendAmount != 26800 {
		t.Fatalf("member effects = %#v", memberSvc)
	}
	if inventorySvc.productID != 10 || inventorySvc.quantity != 1 {
		t.Fatalf("inventory effects = %#v", inventorySvc)
	}
	if len(prints.jobs) != 1 || prints.jobs[0].RefID != 1 {
		t.Fatalf("print jobs = %#v", prints.jobs)
	}
}

func TestPayWechatReturnsPaymentNotEnabledCode(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 26800, PayWechat, 9)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != errcode.PaymentNotEnabled {
		t.Fatalf("err = %v, want payment not enabled", err)
	}
}

func TestPaySettlementAlreadyPaid(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 26800, "cash", 3)
	if err == nil {
		t.Fatal("expected error for already paid settlement")
	}
}

func TestRefundSettlement(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 26800, PaidAmount: 26800}
	svc := NewService(repo)

	err := svc.Refund(1, 1, 3, "顾客要求退款")
	if err != nil {
		t.Fatalf("Refund() error: %v", err)
	}
	// Original should be refunded
	if repo.settlements[1].Status != StatusRefunded {
		t.Errorf("Status = %q, want refunded", repo.settlements[1].Status)
	}
	// A red-ink reversal settlement should be created (ID = mock nextID started at 100)
	redInk, ok := repo.settlements[100]
	if !ok {
		t.Fatal("expected red-ink settlement created at ID 100")
	}
	if redInk.PaidAmount != -26800 {
		t.Errorf("red-ink PaidAmount = %d, want -26800", redInk.PaidAmount)
	}
}

func TestRefundSettlementReversesMemberAndProductEffects(t *testing.T) {
	customerID := int64(100)
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{
		ID: 1, StoreID: 1, CustomerID: &customerID,
		Status: StatusPaid, TotalAmount: 26800, PaidAmount: 26800,
	}
	repo.items[1] = []SettlementItem{{
		SettlementID: 1,
		SourceType:   "product",
		SourceID:     10,
		Name:         "犬粮",
		UnitPrice:    26800,
		Quantity:     2,
		Amount:       53600,
	}}
	memberSvc := &fakeMemberEffects{}
	inventorySvc := &fakeInventoryEffects{}
	svc := NewService(repo, WithMemberEffects(memberSvc), WithInventoryEffects(inventorySvc))

	err := svc.Refund(1, 1, 9, "顾客要求退款")
	if err != nil {
		t.Fatalf("Refund error = %v", err)
	}
	if memberSvc.reverseAmount != 26800 {
		t.Fatalf("member reverse amount = %d, want 26800", memberSvc.reverseAmount)
	}
	if inventorySvc.reversedProductID != 10 || inventorySvc.reversedQuantity != 2 {
		t.Fatalf("inventory reverse = product %d quantity %d, want product 10 quantity 2",
			inventorySvc.reversedProductID, inventorySvc.reversedQuantity)
	}
}

func TestVoidSettlement(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Void(1, 1)
	if err != nil {
		t.Fatalf("Void() error: %v", err)
	}
	if repo.settlements[1].Status != StatusVoid {
		t.Errorf("Status = %q, want void", repo.settlements[1].Status)
	}
}

func TestVoidPaidSettlement(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Void(1, 1)
	if err == nil {
		t.Fatal("expected error for voiding paid settlement")
	}
}

func TestPaymentNotEnabled(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 26800, "wechat", 3)
	if err == nil {
		t.Fatal("expected payment not enabled for wechat")
	}
}

func TestSettlementOpsRejectOtherStore(t *testing.T) {
	cases := map[string]func(*Service) error{
		"pay":    func(s *Service) error { return s.Pay(1, 2, 26800, "cash", 3) },
		"refund": func(s *Service) error { return s.Refund(1, 2, 3, "跨店退款") },
		"void":   func(s *Service) error { return s.Void(1, 2) },
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepo()
			status := StatusUnpaid
			if name == "refund" {
				status = StatusPaid
			}
			repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: status, TotalAmount: 26800, PaidAmount: 26800}
			svc := NewService(repo)

			if err := op(svc); err == nil {
				t.Fatal("expected not-found error for a settlement of another store")
			}
			if repo.settlements[1].Status != status {
				t.Fatalf("status changed to %s", repo.settlements[1].Status)
			}
		})
	}
}

func TestPayRejectsAmountDifferentFromDue(t *testing.T) {
	for _, amount := range []int64{1, 26799, 26801, -26800} {
		repo := newMockRepo()
		repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
		svc := NewService(repo)

		if err := svc.Pay(1, 1, amount, "cash", 3); err == nil {
			t.Fatalf("Pay(amount=%d) should fail", amount)
		}
		if repo.settlements[1].Status != StatusUnpaid || len(repo.payments) != 0 {
			t.Fatalf("amount=%d: settlement changed: %#v", amount, repo.settlements[1])
		}
	}
}

func TestPayWalletRequiresCustomer(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	members := &fakeMemberEffects{}
	svc := NewService(repo, WithMemberEffects(members))

	if err := svc.Pay(1, 1, 26800, PayWallet, 3); err == nil {
		t.Fatal("wallet pay without a customer should fail")
	}
	if repo.settlements[1].Status != StatusUnpaid {
		t.Fatalf("status = %s, want unpaid", repo.settlements[1].Status)
	}
}

func TestRefundWalletPaymentCreditsWallet(t *testing.T) {
	repo := newMockRepo()
	customerID := int64(7)
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, CustomerID: &customerID, Status: StatusUnpaid, TotalAmount: 20000}
	members := &fakeMemberEffects{}
	svc := NewService(repo, WithMemberEffects(members))

	if err := svc.Pay(1, 1, 20000, PayWallet, 3); err != nil {
		t.Fatalf("Pay error = %v", err)
	}
	if err := svc.Refund(1, 1, 3, "顾客要求退款"); err != nil {
		t.Fatalf("Refund error = %v", err)
	}
	if members.walletRefund != 20000 {
		t.Fatalf("wallet refunded = %d, want 20000", members.walletRefund)
	}
}

func TestRefundCashPaymentDoesNotCreditWallet(t *testing.T) {
	repo := newMockRepo()
	customerID := int64(7)
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, CustomerID: &customerID, Status: StatusUnpaid, TotalAmount: 20000}
	members := &fakeMemberEffects{}
	svc := NewService(repo, WithMemberEffects(members))

	if err := svc.Pay(1, 1, 20000, PayCash, 3); err != nil {
		t.Fatalf("Pay error = %v", err)
	}
	if err := svc.Refund(1, 1, 3, "顾客要求退款"); err != nil {
		t.Fatalf("Refund error = %v", err)
	}
	if members.walletRefund != 0 {
		t.Fatalf("wallet refunded = %d, want 0", members.walletRefund)
	}
}

func TestRefundRejectsRedInkReversal(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 0, PaidAmount: -26800}
	svc := NewService(repo)

	if err := svc.Refund(1, 1, 3, "再次退款"); err == nil {
		t.Fatal("refunding a red-ink reversal should fail")
	}
	if repo.settlements[1].Status != StatusPaid {
		t.Fatalf("status = %s, want paid", repo.settlements[1].Status)
	}
}

func TestCreateRejectsNegativeOrEmptyItems(t *testing.T) {
	cases := map[string][]SettlementItemRequest{
		"empty":          nil,
		"negative price": {{SourceType: "product", Name: "猫粮", UnitPrice: -100, Quantity: 1}},
		"negative qty":   {{SourceType: "product", Name: "猫粮", UnitPrice: 100, Quantity: -2}},
	}
	for name, items := range cases {
		repo := newMockRepo()
		svc := NewService(repo)
		if _, err := svc.Create(CreateSettlementRequest{StoreID: 1, BizType: BizRetail, Items: items}); err == nil {
			t.Fatalf("%s: Create should fail", name)
		}
		if len(repo.settlements) != 0 {
			t.Fatalf("%s: settlement created", name)
		}
	}
}

func TestCreateAllowsFreeItem(t *testing.T) {
	svc := NewService(newMockRepo())
	s, err := svc.Create(CreateSettlementRequest{StoreID: 1, BizType: BizService, Items: []SettlementItemRequest{
		{SourceType: "service", Name: "赠送体验", UnitPrice: 0},
	}})
	if err != nil || s.TotalAmount != 0 {
		t.Fatalf("Create free item = %#v, %v", s, err)
	}
}
