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
	// customers and sources map an ID to the tenant that owns it.
	customers map[int64]int64
	sources   map[string]map[int64]mockSource
}

type mockSource struct {
	TenantID int64
	StoreID  int64
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		settlements: make(map[int64]*Settlement),
		items:       make(map[int64][]SettlementItem),
		nextID:      100,
		customers:   map[int64]int64{},
		sources:     map[string]map[int64]mockSource{},
	}
}

func (m *mockRepo) addSource(sourceType string, id, tenantID, storeID int64) {
	if m.sources[sourceType] == nil {
		m.sources[sourceType] = map[int64]mockSource{}
	}
	m.sources[sourceType][id] = mockSource{TenantID: tenantID, StoreID: storeID}
}

func (m *mockRepo) FindByID(tenantID, id, storeID int64) (*Settlement, error) {
	s, ok := m.settlements[id]
	if !ok || s.TenantID != tenantID || (storeID > 0 && s.StoreID != storeID) {
		return nil, gorm.ErrRecordNotFound
	}
	return s, m.findErr
}
func (m *mockRepo) FindByIDForUpdate(tenantID, id, storeID int64) (*Settlement, error) {
	return m.FindByID(tenantID, id, storeID)
}
func (m *mockRepo) FindPayments(tenantID, settlementID int64) ([]Payment, error) {
	var out []Payment
	for _, p := range m.payments {
		if p.SettlementID == settlementID && p.TenantID == tenantID {
			out = append(out, *p)
		}
	}
	return out, nil
}
func (m *mockRepo) Create(tenantID int64, s *Settlement) error {
	s.TenantID = tenantID
	s.ID = m.nextID
	m.nextID++
	m.settlements[s.ID] = s
	return m.createErr
}
func (m *mockRepo) Update(tenantID int64, s *Settlement) error {
	if cur, ok := m.settlements[s.ID]; !ok || cur.TenantID != tenantID {
		return nil // no row of this tenant: nothing updated
	}
	m.settlements[s.ID] = s
	return m.updateErr
}
func (m *mockRepo) CreateItems(tenantID int64, items []SettlementItem) error {
	for i := range items {
		items[i].TenantID = tenantID
	}
	if len(items) > 0 {
		m.items[items[0].SettlementID] = append(m.items[items[0].SettlementID], items...)
	}
	return nil
}
func (m *mockRepo) FindItems(tenantID, settlementID int64) ([]SettlementItem, error) {
	var out []SettlementItem
	for _, it := range m.items[settlementID] {
		if it.TenantID == tenantID {
			out = append(out, it)
		}
	}
	return out, nil
}
func (m *mockRepo) CreatePayment(tenantID int64, p *Payment) error {
	p.TenantID = tenantID
	m.payments = append(m.payments, p)
	return nil
}
func (m *mockRepo) CreateReceipt(tenantID, storeID, settlementID, operatorID int64, content map[string]interface{}) error {
	return nil
}
func (m *mockRepo) ListByStore(tenantID, storeID int64, status string, page, pageSize int) ([]Settlement, int64, error) {
	return nil, 0, nil
}
func (m *mockRepo) CustomerExists(tenantID, customerID int64) (bool, error) {
	owner, ok := m.customers[customerID]
	return ok && owner == tenantID, nil
}
func (m *mockRepo) SourceExists(tenantID, storeID int64, sourceType string, sourceID int64) (bool, error) {
	byID, known := m.sources[sourceType]
	if !known {
		return true, nil
	}
	src, ok := byID[sourceID]
	if !ok || src.TenantID != tenantID {
		return false, nil
	}
	if sourceType != "product" && storeID > 0 && src.StoreID != storeID {
		return false, nil
	}
	return true, nil
}

type fakeMemberEffects struct {
	tenantID      int64
	walletRefund  int64
	walletAmount  int64
	pointsAmount  int64
	spendAmount   int64
	reverseAmount int64
}

func (f *fakeMemberEffects) WalletConsume(tenantID, customerID, amount, storeID, operatorID int64, remark string) error {
	f.tenantID = tenantID
	f.walletAmount = amount
	return nil
}

func (f *fakeMemberEffects) WalletRefund(tenantID, customerID, amount, storeID, operatorID, settlementID int64, remark string) error {
	f.tenantID = tenantID
	f.walletRefund += amount
	return nil
}

func (f *fakeMemberEffects) EarnPoints(tenantID, customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) (int64, error) {
	f.tenantID = tenantID
	f.pointsAmount = amountPaid
	return 268, nil
}

func (f *fakeMemberEffects) ApplyPaidSpend(tenantID, customerID, amountPaid, storeID, operatorID int64, refType string, refID int64) error {
	f.tenantID = tenantID
	f.spendAmount = amountPaid
	return nil
}

func (f *fakeMemberEffects) ReverseSettlement(tenantID, customerID, amountPaid, storeID, operatorID int64, refID int64) error {
	f.tenantID = tenantID
	f.reverseAmount = amountPaid
	return nil
}

type fakeInventoryEffects struct {
	tenantID          int64
	productID         int64
	quantity          int
	reversedProductID int64
	reversedQuantity  int
}

func (f *fakeInventoryEffects) SaleOut(tenantID, storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error {
	f.tenantID = tenantID
	f.productID = productID
	f.quantity = quantity
	return nil
}

func (f *fakeInventoryEffects) ReverseSaleOut(tenantID, storeID, productID int64, quantity int, operatorID int64, refType string, refID int64) error {
	f.tenantID = tenantID
	f.reversedProductID = productID
	f.reversedQuantity = quantity
	return nil
}

type fakePrintJobs struct {
	jobs []fakePrintJob
}

type fakePrintJob struct {
	TenantID   int64
	StoreID    int64
	RefID      int64
	OperatorID int64
	Content    map[string]interface{}
}

func (f *fakePrintJobs) CreateReceipt(tenantID, storeID, settlementID, operatorID int64, content map[string]interface{}) error {
	f.jobs = append(f.jobs, fakePrintJob{TenantID: tenantID, StoreID: storeID, RefID: settlementID, OperatorID: operatorID, Content: content})
	return nil
}

func TestCreateSettlement(t *testing.T) {
	repo := newMockRepo()
	repo.customers[1] = 1
	repo.addSource("appointment", 1, 1, 1)
	svc := NewService(repo)

	req := CreateSettlementRequest{
		StoreID:    1,
		CustomerID: 1,
		BizType:    "service",
		Items: []SettlementItemRequest{
			{SourceType: "appointment", SourceID: 1, Name: "全套SPA", UnitPrice: 26800, Quantity: 1},
		},
	}
	s, err := svc.Create(1, req)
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
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 1, 26800, "cash", 3)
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
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, CustomerID: &customerID, Status: StatusUnpaid, TotalAmount: 26800}
	repo.items[1] = []SettlementItem{{TenantID: 1, SettlementID: 1, SourceType: "product", SourceID: 10, Name: "犬粮", UnitPrice: 26800, Quantity: 1, Amount: 26800}}
	memberSvc := &fakeMemberEffects{}
	inventorySvc := &fakeInventoryEffects{}
	prints := &fakePrintJobs{}
	svc := NewService(repo, WithMemberEffects(memberSvc), WithInventoryEffects(inventorySvc), WithPrintJobs(prints))

	err := svc.Pay(1, 1, 1, 26800, PayWallet, 9)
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
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 1, 26800, PayWechat, 9)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != errcode.PaymentNotEnabled {
		t.Fatalf("err = %v, want payment not enabled", err)
	}
}

func TestPaySettlementAlreadyPaid(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 1, 26800, "cash", 3)
	if err == nil {
		t.Fatal("expected error for already paid settlement")
	}
}

func TestRefundSettlement(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 26800, PaidAmount: 26800}
	svc := NewService(repo)

	err := svc.Refund(1, 1, 1, 3, "顾客要求退款")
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
		ID: 1, TenantID: 1, StoreID: 1, CustomerID: &customerID,
		Status: StatusPaid, TotalAmount: 26800, PaidAmount: 26800,
	}
	repo.items[1] = []SettlementItem{{
		TenantID:     1,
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

	err := svc.Refund(1, 1, 1, 9, "顾客要求退款")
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
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Void(1, 1, 1)
	if err != nil {
		t.Fatalf("Void() error: %v", err)
	}
	if repo.settlements[1].Status != StatusVoid {
		t.Errorf("Status = %q, want void", repo.settlements[1].Status)
	}
}

func TestVoidPaidSettlement(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Void(1, 1, 1)
	if err == nil {
		t.Fatal("expected error for voiding paid settlement")
	}
}

func TestPaymentNotEnabled(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	svc := NewService(repo)

	err := svc.Pay(1, 1, 1, 26800, "wechat", 3)
	if err == nil {
		t.Fatal("expected payment not enabled for wechat")
	}
}

func TestSettlementOpsRejectOtherStore(t *testing.T) {
	cases := map[string]func(*Service) error{
		"pay":    func(s *Service) error { return s.Pay(1, 1, 2, 26800, "cash", 3) },
		"refund": func(s *Service) error { return s.Refund(1, 1, 2, 3, "跨店退款") },
		"void":   func(s *Service) error { return s.Void(1, 1, 2) },
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepo()
			status := StatusUnpaid
			if name == "refund" {
				status = StatusPaid
			}
			repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: status, TotalAmount: 26800, PaidAmount: 26800}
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
		repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
		svc := NewService(repo)

		if err := svc.Pay(1, 1, 1, amount, "cash", 3); err == nil {
			t.Fatalf("Pay(amount=%d) should fail", amount)
		}
		if repo.settlements[1].Status != StatusUnpaid || len(repo.payments) != 0 {
			t.Fatalf("amount=%d: settlement changed: %#v", amount, repo.settlements[1])
		}
	}
}

func TestPayWalletRequiresCustomer(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	members := &fakeMemberEffects{}
	svc := NewService(repo, WithMemberEffects(members))

	if err := svc.Pay(1, 1, 1, 26800, PayWallet, 3); err == nil {
		t.Fatal("wallet pay without a customer should fail")
	}
	if repo.settlements[1].Status != StatusUnpaid {
		t.Fatalf("status = %s, want unpaid", repo.settlements[1].Status)
	}
}

func TestRefundWalletPaymentCreditsWallet(t *testing.T) {
	repo := newMockRepo()
	customerID := int64(7)
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, CustomerID: &customerID, Status: StatusUnpaid, TotalAmount: 20000}
	members := &fakeMemberEffects{}
	svc := NewService(repo, WithMemberEffects(members))

	if err := svc.Pay(1, 1, 1, 20000, PayWallet, 3); err != nil {
		t.Fatalf("Pay error = %v", err)
	}
	if err := svc.Refund(1, 1, 1, 3, "顾客要求退款"); err != nil {
		t.Fatalf("Refund error = %v", err)
	}
	if members.walletRefund != 20000 {
		t.Fatalf("wallet refunded = %d, want 20000", members.walletRefund)
	}
}

func TestRefundCashPaymentDoesNotCreditWallet(t *testing.T) {
	repo := newMockRepo()
	customerID := int64(7)
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, CustomerID: &customerID, Status: StatusUnpaid, TotalAmount: 20000}
	members := &fakeMemberEffects{}
	svc := NewService(repo, WithMemberEffects(members))

	if err := svc.Pay(1, 1, 1, 20000, PayCash, 3); err != nil {
		t.Fatalf("Pay error = %v", err)
	}
	if err := svc.Refund(1, 1, 1, 3, "顾客要求退款"); err != nil {
		t.Fatalf("Refund error = %v", err)
	}
	if members.walletRefund != 0 {
		t.Fatalf("wallet refunded = %d, want 0", members.walletRefund)
	}
}

func TestRefundRejectsRedInkReversal(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusPaid, TotalAmount: 0, PaidAmount: -26800}
	svc := NewService(repo)

	if err := svc.Refund(1, 1, 1, 3, "再次退款"); err == nil {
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
		if _, err := svc.Create(1, CreateSettlementRequest{StoreID: 1, BizType: BizRetail, Items: items}); err == nil {
			t.Fatalf("%s: Create should fail", name)
		}
		if len(repo.settlements) != 0 {
			t.Fatalf("%s: settlement created", name)
		}
	}
}

func TestCreateAllowsFreeItem(t *testing.T) {
	svc := NewService(newMockRepo())
	s, err := svc.Create(1, CreateSettlementRequest{StoreID: 1, BizType: BizService, Items: []SettlementItemRequest{
		{SourceType: "service", Name: "赠送体验", UnitPrice: 0},
	}})
	if err != nil || s.TotalAmount != 0 {
		t.Fatalf("Create free item = %#v, %v", s, err)
	}
}

func TestCreateSetsTenantOnSettlementAndItems(t *testing.T) {
	repo := newMockRepo()
	repo.customers[5] = 7
	repo.addSource("product", 10, 7, 0)
	s, err := NewService(repo).Create(7, CreateSettlementRequest{StoreID: 3, CustomerID: 5, BizType: BizRetail, Items: []SettlementItemRequest{
		{SourceType: "product", SourceID: 10, Name: "猫粮", UnitPrice: 100, Quantity: 1},
	}})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if s.TenantID != 7 {
		t.Fatalf("settlement tenant = %d, want 7", s.TenantID)
	}
	for _, it := range repo.items[s.ID] {
		if it.TenantID != 7 {
			t.Fatalf("item tenant = %d, want 7", it.TenantID)
		}
	}
}

func TestCreateRejectsReferencesOfOtherTenant(t *testing.T) {
	cases := map[string]struct {
		req     CreateSettlementRequest
		wantMsg string
	}{
		"customer": {CreateSettlementRequest{StoreID: 1, CustomerID: 50, BizType: BizService, Items: []SettlementItemRequest{
			{SourceType: "recharge", Name: "充值", UnitPrice: 100},
		}}, "会员不存在"},
		"product": {CreateSettlementRequest{StoreID: 1, BizType: BizRetail, Items: []SettlementItemRequest{
			{SourceType: "product", SourceID: 60, Name: "猫粮", UnitPrice: 100},
		}}, "商品不存在"},
		"appointment": {CreateSettlementRequest{StoreID: 1, BizType: BizService, Items: []SettlementItemRequest{
			{SourceType: "appointment", SourceID: 70, Name: "洗护", UnitPrice: 100},
		}}, "预约不存在"},
		"boarding order": {CreateSettlementRequest{StoreID: 1, BizType: BizBoarding, Items: []SettlementItemRequest{
			{SourceType: "boarding_order", SourceID: 80, Name: "寄养", UnitPrice: 100},
		}}, "寄养订单不存在"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepo()
			// All referenced rows belong to tenant 2; the caller is tenant 1.
			repo.customers[50] = 2
			repo.addSource("product", 60, 2, 0)
			repo.addSource("appointment", 70, 2, 1)
			repo.addSource("boarding_order", 80, 2, 1)

			_, err := NewService(repo).Create(1, tc.req)
			var appErr *apperr.AppError
			if !errors.As(err, &appErr) || appErr.HTTPStatus != 404 || appErr.Message != tc.wantMsg {
				t.Fatalf("err = %#v, want not found %q", err, tc.wantMsg)
			}
			if len(repo.settlements) != 0 {
				t.Fatal("settlement created for another tenant's reference")
			}

			// The same IDs that do not exist at all give the same error.
			_, err2 := NewService(newMockRepoWithKnownSourceTypes()).Create(1, tc.req)
			var appErr2 *apperr.AppError
			if !errors.As(err2, &appErr2) || appErr2.Code != appErr.Code || appErr2.Message != appErr.Message {
				t.Fatalf("missing row err = %#v, other tenant err = %#v; must be identical", err2, err)
			}
		})
	}
}

func newMockRepoWithKnownSourceTypes() *mockRepo {
	repo := newMockRepo()
	for _, st := range []string{"product", "appointment", "boarding_order"} {
		repo.sources[st] = map[int64]mockSource{}
	}
	return repo
}

func TestCreateRejectsStoreLevelSourceOfOtherStore(t *testing.T) {
	repo := newMockRepo()
	repo.addSource("appointment", 70, 1, 2)
	_, err := NewService(repo).Create(1, CreateSettlementRequest{StoreID: 1, BizType: BizService, Items: []SettlementItemRequest{
		{SourceType: "appointment", SourceID: 70, Name: "洗护", UnitPrice: 100},
	}})
	if err == nil {
		t.Fatal("expected not found for an appointment of another store")
	}
}

func TestSettlementOpsRejectOtherTenant(t *testing.T) {
	cases := map[string]func(*Service) error{
		"pay":    func(s *Service) error { return s.Pay(2, 1, 0, 26800, "cash", 3) },
		"refund": func(s *Service) error { return s.Refund(2, 1, 0, 3, "跨商户退款") },
		"void":   func(s *Service) error { return s.Void(2, 1, 0) },
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepo()
			status := StatusUnpaid
			if name == "refund" {
				status = StatusPaid
			}
			repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: status, TotalAmount: 26800, PaidAmount: 26800}
			members := &fakeMemberEffects{}
			svc := NewService(repo, WithMemberEffects(members))

			// storeID 0 (wildcard) must still be limited to the caller's tenant.
			err := op(svc)
			var appErr *apperr.AppError
			if !errors.As(err, &appErr) || appErr.Message != "结算单不存在" {
				t.Fatalf("err = %v, want 结算单不存在", err)
			}
			if repo.settlements[1].Status != status || len(repo.payments) != 0 || len(repo.settlements) != 1 {
				t.Fatalf("another tenant's settlement changed: %#v", repo.settlements[1])
			}
		})
	}
}

func TestPayPassesTenantToCollaborators(t *testing.T) {
	customerID := int64(100)
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 4, StoreID: 1, CustomerID: &customerID, Status: StatusUnpaid, TotalAmount: 500}
	repo.items[1] = []SettlementItem{{TenantID: 4, SettlementID: 1, SourceType: "product", SourceID: 10, Quantity: 1, UnitPrice: 500, Amount: 500}}
	members := &fakeMemberEffects{}
	inv := &fakeInventoryEffects{}
	prints := &fakePrintJobs{}
	svc := NewService(repo, WithMemberEffects(members), WithInventoryEffects(inv), WithPrintJobs(prints))

	if err := svc.Pay(4, 1, 1, 500, PayWallet, 9); err != nil {
		t.Fatalf("Pay error = %v", err)
	}
	if members.tenantID != 4 || inv.tenantID != 4 || len(prints.jobs) != 1 || prints.jobs[0].TenantID != 4 {
		t.Fatalf("tenant not passed: members=%d inventory=%d prints=%#v", members.tenantID, inv.tenantID, prints.jobs)
	}
	if len(repo.payments) != 1 || repo.payments[0].TenantID != 4 {
		t.Fatalf("payment tenant = %#v", repo.payments)
	}
}
