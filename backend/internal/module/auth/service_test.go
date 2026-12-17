package auth

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// mockRepo implements Repository for testing
type mockRepo struct {
	tenants      map[string]*Tenant
	users        map[string]*User
	stores       map[int64][]StoreInfo
	permissions  map[int64][]string
	storeRoles   map[int64]*UserStoreRole
	lastStoreErr error
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		tenants: map[string]*Tenant{
			"default": {ID: 1, Code: "default", Name: "默认商户", Status: TenantActive},
		},
		users:       make(map[string]*User),
		stores:      make(map[int64][]StoreInfo),
		permissions: make(map[int64][]string),
		storeRoles:  make(map[int64]*UserStoreRole),
	}
}

func (m *mockRepo) FindTenantByCode(code string) (*Tenant, error) {
	t, ok := m.tenants[code]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return t, nil
}

func (m *mockRepo) FindTenantByID(id int64) (*Tenant, error) {
	for _, t := range m.tenants {
		if t.ID == id {
			return t, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

// FindUserByUsername matches a user only within their own tenant.
func (m *mockRepo) FindUserByUsername(tenantID int64, username string) (*User, error) {
	for _, u := range m.users {
		if u.Username == username && u.TenantID == tenantID {
			return u, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func newTestService(repo *mockRepo) *Service {
	return NewService(repo, "access-secret-32-chars-minimum!!", "refresh-secret-32-chars-minimum!!",
		WithDefaultTenant("default"))
}

func (m *mockRepo) FindUserByID(id int64) (*User, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (m *mockRepo) FindUserStores(userID int64) ([]StoreInfo, error) {
	return m.stores[userID], nil
}

func (m *mockRepo) FindUserPermissions(userID, storeID int64) ([]string, error) {
	return m.permissions[userID], nil
}

func (m *mockRepo) FindUserStoreRole(userID, storeID int64) (*UserStoreRole, error) {
	usr, ok := m.storeRoles[storeID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return usr, nil
}

func (m *mockRepo) UpdateLastStore(userID, storeID int64) error {
	return m.lastStoreErr
}

func (m *mockRepo) IncrementFailedLogin(userID int64, lockedUntil *time.Time) error {
	for _, u := range m.users {
		if u.ID == userID {
			u.FailedLoginCount++
			u.LockedUntil = lockedUntil
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}

func (m *mockRepo) ResetFailedLogin(userID int64) error {
	for _, u := range m.users {
		if u.ID == userID {
			u.FailedLoginCount = 0
			u.LockedUntil = nil
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}

func mustHashPassword(pw string) string {
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(hash)
}

func TestLoginLocksAccountAfterFiveFailures(t *testing.T) {
	repo := newMockRepo()
	repo.users["admin"] = &User{TenantID: 1,
		ID:           1,
		Username:     "admin",
		PasswordHash: mustHashPassword("pawprint123"),
		Status:       1,
	}
	repo.stores[1] = []StoreInfo{{ID: 1, Name: "旗舰店", Role: "super_admin"}}

	svc := newTestService(repo)
	for i := 0; i < 5; i++ {
		_, err := svc.Login("", "admin", "wrong-password")
		if err == nil {
			t.Fatalf("failure %d returned nil error", i+1)
		}
	}

	_, err := svc.Login("", "admin", "pawprint123")
	if err == nil {
		t.Fatal("expected locked account error")
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != errcode.Unauthenticated {
		t.Fatalf("expected unauthenticated lockout error, got %v", err)
	}
}

func TestLoginSuccess(t *testing.T) {
	repo := newMockRepo()
	repo.users["admin"] = &User{TenantID: 1,
		ID:           1,
		Username:     "admin",
		PasswordHash: mustHashPassword("pawprint123"),
		DisplayName:  "管理员",
		Status:       1,
	}
	repo.stores[1] = []StoreInfo{
		{ID: 1, Name: "旗舰店", Role: "super_admin"},
	}

	svc := newTestService(repo)

	resp, err := svc.Login("", "admin", "pawprint123")
	if err != nil {
		t.Fatalf("Login() error: %v", err)
	}
	if resp.AccessToken == "" {
		t.Error("access token should not be empty")
	}
	if resp.RefreshToken == "" {
		t.Error("refresh token should not be empty")
	}
	if len(resp.Stores) != 1 {
		t.Errorf("stores count = %d, want 1", len(resp.Stores))
	}
	if resp.Stores[0].Role != "super_admin" {
		t.Errorf("role = %q, want super_admin", resp.Stores[0].Role)
	}
}

func TestLoginBadPassword(t *testing.T) {
	repo := newMockRepo()
	repo.users["admin"] = &User{TenantID: 1,
		ID: 1, Username: "admin",
		PasswordHash: mustHashPassword("correct"),
		Status:       1,
	}

	svc := newTestService(repo)

	_, err := svc.Login("", "admin", "wrong")
	if err == nil {
		t.Fatal("expected error for wrong password")
	}
	if ae, ok := err.(interface{ CodeValue() int }); ok {
		t.Errorf("unexpected interface")
		_ = ae
	}
}

func TestLoginUserNotFound(t *testing.T) {
	repo := newMockRepo()
	svc := newTestService(repo)

	_, err := svc.Login("", "nonexistent", "pw")
	if err == nil {
		t.Fatal("expected error for nonexistent user")
	}
}

func TestRefreshToken(t *testing.T) {
	repo := newMockRepo()
	repo.users["admin"] = &User{TenantID: 1, ID: 1, Username: "admin", Status: 1,
		PasswordHash: mustHashPassword("pw")}
	repo.stores[1] = []StoreInfo{{ID: 1, Name: "旗舰店", Role: "super_admin"}}

	svc := newTestService(repo)

	loginResp, err := svc.Login("", "admin", "pw")
	if err != nil {
		t.Fatalf("Login() error: %v", err)
	}

	resp, err := svc.RefreshToken(loginResp.RefreshToken)
	if err != nil {
		t.Fatalf("RefreshToken() error: %v", err)
	}
	if resp.AccessToken == "" {
		t.Error("new access token should not be empty")
	}
}

func TestSwitchStoreUnauthorized(t *testing.T) {
	repo := newMockRepo()
	svc := newTestService(repo)

	_, err := svc.SwitchStore(1, 1, 999)
	if err == nil {
		t.Fatal("expected error for unauthorized store")
	}
}

func TestParseAccessToken(t *testing.T) {
	repo := newMockRepo()
	repo.users["admin"] = &User{TenantID: 1, ID: 1, Username: "admin", Status: 1,
		PasswordHash: mustHashPassword("pw")}
	repo.stores[1] = []StoreInfo{{ID: 1, Name: "旗舰店", Role: "super_admin"}}

	svc := newTestService(repo)

	resp, _ := svc.Login("", "admin", "pw")
	claims, err := svc.ParseAccessToken(resp.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccessToken() error: %v", err)
	}
	if claims.UserID != 1 {
		t.Errorf("UserID = %d, want 1", claims.UserID)
	}
	if claims.Role != "super_admin" {
		t.Errorf("Role = %q, want super_admin", claims.Role)
	}
}

func TestVerifyStoreAccess(t *testing.T) {
	repo := newMockRepo()
	repo.storeRoles[1] = &UserStoreRole{
		UserID: 1, StoreID: 1, RoleID: 1,
		Role: Role{Code: "store_manager", Name: "店长"},
	}

	svc := newTestService(repo)

	info, err := svc.VerifyStoreAccess(1, 1)
	if err != nil {
		t.Fatalf("VerifyStoreAccess() error: %v", err)
	}
	if info.Role != "store_manager" {
		t.Errorf("Role = %q, want store_manager", info.Role)
	}
}

func TestGetPermissions(t *testing.T) {
	repo := newMockRepo()
	repo.permissions[1] = []string{"appointment:create", "dashboard:view"}

	svc := newTestService(repo)

	perms, err := svc.GetPermissions(1, 1)
	if err != nil {
		t.Fatalf("GetPermissions() error: %v", err)
	}
	if len(perms) != 2 {
		t.Errorf("perms count = %d, want 2", len(perms))
	}
}

func TestLoginAfterExpiredLockAllowsFreshAttempts(t *testing.T) {
	repo := newMockRepo()
	expired := time.Now().UTC().Add(-time.Minute)
	repo.users["admin"] = &User{TenantID: 1,
		ID:               1,
		Username:         "admin",
		PasswordHash:     mustHashPassword("pawprint123"),
		Status:           1,
		FailedLoginCount: 5,
		LockedUntil:      &expired,
	}
	repo.stores[1] = []StoreInfo{{ID: 1, Name: "旗舰店", Role: "super_admin"}}
	svc := newTestService(repo)

	// One typo after the lock expired must not re-lock the account.
	if _, err := svc.Login("", "admin", "wrong-password"); err == nil {
		t.Fatal("wrong password should fail")
	}
	u := repo.users["admin"]
	if u.FailedLoginCount != 1 {
		t.Fatalf("FailedLoginCount = %d, want 1", u.FailedLoginCount)
	}
	if u.LockedUntil != nil {
		t.Fatalf("account re-locked after one failure: %v", u.LockedUntil)
	}
	if _, err := svc.Login("", "admin", "pawprint123"); err != nil {
		t.Fatalf("correct password after expired lock: %v", err)
	}
}

func TestRefreshKeepsLastUsedStore(t *testing.T) {
	repo := newMockRepo()
	last := int64(2)
	repo.users["admin"] = &User{TenantID: 1, ID: 1, Username: "admin", PasswordHash: mustHashPassword("pawprint123"), Status: 1, LastStoreID: &last}
	repo.stores[1] = []StoreInfo{{ID: 1, Name: "旗舰店", Role: "store_manager"}, {ID: 2, Name: "分店", Role: "front_desk"}}
	svc := newTestService(repo)

	login, err := svc.Login("", "admin", "pawprint123")
	if err != nil {
		t.Fatalf("Login error = %v", err)
	}
	if login.CurrentStoreID != 2 {
		t.Fatalf("login store = %d, want last-used store 2", login.CurrentStoreID)
	}

	refreshed, err := svc.RefreshToken(login.RefreshToken)
	if err != nil {
		t.Fatalf("RefreshToken error = %v", err)
	}
	claims, err := svc.ParseAccessToken(refreshed.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccessToken error = %v", err)
	}
	if claims.StoreID != 2 || claims.Role != "front_desk" || refreshed.CurrentStoreID != 2 {
		t.Fatalf("refreshed token store=%d role=%s current=%d, want store 2 front_desk", claims.StoreID, claims.Role, refreshed.CurrentStoreID)
	}
}

func TestLoginFallsBackToFirstStoreWhenLastStoreRevoked(t *testing.T) {
	repo := newMockRepo()
	revoked := int64(9)
	repo.users["admin"] = &User{TenantID: 1, ID: 1, Username: "admin", PasswordHash: mustHashPassword("pawprint123"), Status: 1, LastStoreID: &revoked}
	repo.stores[1] = []StoreInfo{{ID: 1, Name: "旗舰店", Role: "store_manager"}}
	svc := newTestService(repo)

	login, err := svc.Login("", "admin", "pawprint123")
	if err != nil {
		t.Fatalf("Login error = %v", err)
	}
	if login.CurrentStoreID != 1 {
		t.Fatalf("login store = %d, want 1", login.CurrentStoreID)
	}
}
