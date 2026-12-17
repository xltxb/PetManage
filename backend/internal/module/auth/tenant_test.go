package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

const (
	testAccess  = "access-secret-32-chars-minimum!!"
	testRefresh = "refresh-secret-32-chars-minimum!!"
)

// twoTenants has an "admin" in each of two tenants, with different passwords.
func twoTenants() *mockRepo {
	repo := newMockRepo()
	repo.tenants["t2"] = &Tenant{ID: 2, Code: "t2", Name: "二号商户", Status: TenantActive}
	repo.users["admin@1"] = &User{ID: 1, TenantID: 1, Username: "admin", PasswordHash: mustHashPassword("one"), Status: 1}
	repo.users["admin@2"] = &User{ID: 2, TenantID: 2, Username: "admin", PasswordHash: mustHashPassword("two"), Status: 1}
	repo.stores[1] = []StoreInfo{{ID: 1, Name: "一号店", Role: "super_admin"}}
	repo.stores[2] = []StoreInfo{{ID: 7, Name: "二号店", Role: "super_admin"}}
	return repo
}

func codeOf(err error) int {
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return 0
}

func TestLoginFindsUserWithinNamedTenant(t *testing.T) {
	svc := newTestService(twoTenants())

	resp, err := svc.Login("t2", "admin", "two")
	if err != nil {
		t.Fatalf("login to t2: %v", err)
	}
	claims, err := svc.ParseAccessToken(resp.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if claims.TenantID != 2 || claims.UserID != 2 || claims.StoreID != 7 {
		t.Fatalf("claims tid=%d uid=%d store=%d, want 2/2/7", claims.TenantID, claims.UserID, claims.StoreID)
	}
	if resp.Tenant.ID != 2 || resp.Tenant.Code != "t2" || resp.Tenant.Name != "二号商户" {
		t.Fatalf("tenant in response = %+v", resp.Tenant)
	}

	// The other tenant's password does not work here, and vice versa.
	if _, err := svc.Login("t2", "admin", "one"); codeOf(err) != errcode.Unauthenticated {
		t.Fatalf("t2 with tenant 1's password: %v", err)
	}
	// No tenant code means the default tenant (id 1).
	resp, err = svc.Login("", "admin", "one")
	if err != nil {
		t.Fatalf("login to default tenant: %v", err)
	}
	if claims, _ := svc.ParseAccessToken(resp.AccessToken); claims.TenantID != 1 {
		t.Fatalf("default login tid = %d, want 1", claims.TenantID)
	}
}

func TestLoginUnknownTenantLooksLikeBadPassword(t *testing.T) {
	svc := newTestService(twoTenants())
	_, unknown := svc.Login("nope", "admin", "two")
	_, badPassword := svc.Login("t2", "admin", "wrong")
	if unknown == nil || badPassword == nil || unknown.Error() != badPassword.Error() {
		t.Fatalf("unknown tenant %v, bad password %v: want the same error", unknown, badPassword)
	}
}

func TestLoginWithoutTenantCodeNeedsDefault(t *testing.T) {
	svc := NewService(twoTenants(), testAccess, testRefresh) // no default tenant
	if _, err := svc.Login("", "admin", "one"); codeOf(err) != errcode.BadRequest {
		t.Fatalf("login without tenant code: %v, want bad request", err)
	}
	if _, err := svc.Login("default", "admin", "one"); err != nil {
		t.Fatalf("login naming the tenant: %v", err)
	}
}

func TestLoginToDisabledTenant(t *testing.T) {
	repo := twoTenants()
	repo.tenants["t2"].Status = TenantDisabled
	svc := newTestService(repo)

	// A wrong password says nothing about the tenant being disabled.
	if _, err := svc.Login("t2", "admin", "wrong"); codeOf(err) != errcode.Unauthenticated {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := svc.Login("t2", "admin", "two"); codeOf(err) != errcode.TenantDisabled {
		t.Fatalf("right password: %v, want tenant disabled", err)
	}
}

func TestRefreshChecksTenant(t *testing.T) {
	repo := twoTenants()
	svc := newTestService(repo)
	resp, err := svc.Login("t2", "admin", "two")
	if err != nil {
		t.Fatal(err)
	}

	refreshed, err := svc.RefreshToken(resp.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if claims, _ := svc.ParseAccessToken(refreshed.AccessToken); claims.TenantID != 2 {
		t.Fatalf("refreshed tid = %d, want 2", claims.TenantID)
	}

	repo.tenants["t2"].Status = TenantDisabled
	if _, err := svc.RefreshToken(resp.RefreshToken); codeOf(err) != errcode.TenantDisabled {
		t.Fatalf("refresh in disabled tenant: %v", err)
	}

	// A user moved to another tenant cannot refresh the old token.
	repo.tenants["t2"].Status = TenantActive
	repo.users["admin@2"].TenantID = 1
	if _, err := svc.RefreshToken(resp.RefreshToken); codeOf(err) != errcode.Unauthenticated {
		t.Fatalf("refresh after tenant change: %v", err)
	}
}

func TestTokensWithoutTenantAreRejected(t *testing.T) {
	svc := newTestService(twoTenants())
	exp := jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}

	access, _ := jwt.NewWithClaims(jwt.SigningMethodHS256,
		AccessClaims{RegisteredClaims: exp, UserID: 1, StoreID: 1, Role: "super_admin"}).SignedString([]byte(testAccess))
	if _, err := svc.ParseAccessToken(access); err == nil {
		t.Fatal("access token without tid was accepted")
	}
	refresh, _ := jwt.NewWithClaims(jwt.SigningMethodHS256,
		RefreshClaims{RegisteredClaims: exp, UserID: 1}).SignedString([]byte(testRefresh))
	if _, err := svc.RefreshToken(refresh); err == nil {
		t.Fatal("refresh token without tid was accepted")
	}
}

func TestSwitchStoreCarriesTenant(t *testing.T) {
	repo := twoTenants()
	repo.storeRoles[7] = &UserStoreRole{UserID: 2, StoreID: 7, Role: Role{Code: "store_manager"}}
	svc := newTestService(repo)

	resp, err := svc.SwitchStore(2, 2, 7)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := svc.ParseAccessToken(resp.AccessToken)
	if err != nil || claims.TenantID != 2 || claims.StoreID != 7 {
		t.Fatalf("claims %+v err %v, want tid 2 store 7", claims, err)
	}
}

func TestTenantActive(t *testing.T) {
	repo := twoTenants()
	repo.tenants["t2"].Status = TenantDisabled
	svc := newTestService(repo)
	for _, c := range []struct {
		id   int64
		want bool
	}{{1, true}, {2, false}, {99, false}} {
		got, err := svc.TenantActive(c.id)
		if err != nil || got != c.want {
			t.Fatalf("TenantActive(%d) = %v, %v; want %v", c.id, got, err, c.want)
		}
	}
}
