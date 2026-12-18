package platform

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

type fakeRepo struct {
	admins   map[string]*Admin
	tenants  map[int64]*TenantView
	created  []CreateTenantRequest
	hashes   map[string]string // "tenant/user" -> hash
	nextID   int64
	failNext error
}

func newFakeRepo() *fakeRepo {
	hash, _ := bcrypt.GenerateFromPassword([]byte("platform-pw"), bcrypt.MinCost)
	return &fakeRepo{
		admins:  map[string]*Admin{"ops": {ID: 1, Username: "ops", PasswordHash: string(hash), Status: 1}},
		tenants: map[int64]*TenantView{1: {ID: 1, Code: "default", Name: "默认商户", Status: 1}},
		hashes:  map[string]string{"1/admin": "old"},
		nextID:  2,
	}
}

func (f *fakeRepo) FindAdmin(username string) (*Admin, error) {
	a, ok := f.admins[username]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return a, nil
}

func (f *fakeRepo) ListTenants() ([]TenantView, error) {
	var out []TenantView
	for i := int64(1); i < f.nextID; i++ {
		if t, ok := f.tenants[i]; ok {
			out = append(out, *t)
		}
	}
	return out, nil
}

func (f *fakeRepo) GetTenant(id int64) (*TenantView, error) {
	t, ok := f.tenants[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return t, nil
}

func (f *fakeRepo) SetTenantStatus(id int64, status int16) (bool, error) {
	t, ok := f.tenants[id]
	if ok {
		t.Status = status
	}
	return ok, nil
}

func (f *fakeRepo) CreateTenant(req CreateTenantRequest, hash string) (int64, error) {
	for _, t := range f.tenants {
		if t.Code == req.Code {
			return 0, ErrCodeTaken
		}
	}
	id := f.nextID
	f.nextID++
	f.tenants[id] = &TenantView{ID: id, Code: req.Code, Name: req.Name, Status: 1, StoreCount: 1, UserCount: 1}
	f.created = append(f.created, req)
	f.hashes[itoa(id)+"/"+req.AdminUsername] = hash
	return id, nil
}

func (f *fakeRepo) ResetPassword(tenantID int64, username, hash string) (bool, error) {
	key := itoa(tenantID) + "/" + username
	if _, ok := f.hashes[key]; !ok {
		return false, nil
	}
	f.hashes[key] = hash
	return true, nil
}

func itoa(n int64) string { return string(rune('0' + n)) }

func newTestService() (*Service, *fakeRepo) {
	repo := newFakeRepo()
	svc := NewService(repo, "platform-secret")
	svc.cost = bcrypt.MinCost
	return svc, repo
}

func codeOf(err error) int {
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return 0
}

func TestLoginAndToken(t *testing.T) {
	svc, _ := newTestService()
	if _, err := svc.Login(LoginRequest{Username: "ops", Password: "wrong"}); codeOf(err) != errcode.Unauthenticated {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := svc.Login(LoginRequest{Username: "nobody", Password: "platform-pw"}); codeOf(err) != errcode.Unauthenticated {
		t.Fatalf("unknown admin: %v", err)
	}
	data, err := svc.Login(LoginRequest{Username: " ops ", Password: "platform-pw"})
	if err != nil || data["username"] != "ops" {
		t.Fatalf("login: %v %v", data, err)
	}
	if id, err := svc.ParseToken(data["access"]); err != nil || id != 1 {
		t.Fatalf("ParseToken = %d, %v", id, err)
	}
	// A token signed with another key (e.g. a staff token) is refused.
	other := NewService(newFakeRepo(), "staff-secret")
	foreign, _ := other.Login(LoginRequest{Username: "ops", Password: "platform-pw"})
	if _, err := svc.ParseToken(foreign["access"]); err == nil {
		t.Fatal("accepted a token signed with another key")
	}
	// Right key, wrong audience.
	wrongAud, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{Audience: jwt.ClaimStrings{"staff"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		AdminID:          1,
	}).SignedString([]byte("platform-secret"))
	if _, err := svc.ParseToken(wrongAud); err == nil {
		t.Fatal("accepted a token for another audience")
	}
}

func TestCreateTenantValidates(t *testing.T) {
	svc, repo := newTestService()
	ok := CreateTenantRequest{Code: "acme", Name: "Acme 宠物", StoreName: "一号店", AdminUsername: "boss", AdminPassword: "12345678"}
	for name, mutate := range map[string]func(*CreateTenantRequest){
		"code uppercase":  func(r *CreateTenantRequest) { r.Code = "ACME" },
		"code too short":  func(r *CreateTenantRequest) { r.Code = "a" },
		"code with space": func(r *CreateTenantRequest) { r.Code = "ac me" },
		"no name":         func(r *CreateTenantRequest) { r.Name = " " },
		"no store":        func(r *CreateTenantRequest) { r.StoreName = "" },
		"no admin":        func(r *CreateTenantRequest) { r.AdminUsername = "" },
		"short password":  func(r *CreateTenantRequest) { r.AdminPassword = "1234567" },
	} {
		req := ok
		mutate(&req)
		if _, err := svc.CreateTenant(req); codeOf(err) != errcode.BadRequest {
			t.Errorf("%s: %v, want bad request", name, err)
		}
	}
	if len(repo.created) != 0 {
		t.Fatalf("invalid requests created %d tenants", len(repo.created))
	}

	view, err := svc.CreateTenant(ok)
	if err != nil || view.Code != "acme" || view.Status != 1 {
		t.Fatalf("create: %+v %v", view, err)
	}
	if got := repo.created[0]; got.AdminDisplayName != "boss" {
		t.Fatalf("display name defaults to the username, got %q", got.AdminDisplayName)
	}
	if bcrypt.CompareHashAndPassword([]byte(repo.hashes[itoa(view.ID)+"/boss"]), []byte("12345678")) != nil {
		t.Fatal("admin password not stored as a bcrypt hash of the given password")
	}
	if _, err := svc.CreateTenant(ok); codeOf(err) != errcode.ResourceConflict {
		t.Fatalf("duplicate code: %v", err)
	}
}

func TestDisableEnableAndResetPassword(t *testing.T) {
	svc, repo := newTestService()
	if err := svc.SetTenantActive(1, false); err != nil || repo.tenants[1].Status != 2 {
		t.Fatalf("disable: %v status %d", err, repo.tenants[1].Status)
	}
	if err := svc.SetTenantActive(1, true); err != nil || repo.tenants[1].Status != 1 {
		t.Fatalf("enable: %v", err)
	}
	if err := svc.SetTenantActive(99, false); codeOf(err) != errcode.NotFound {
		t.Fatalf("unknown tenant: %v", err)
	}
	if err := svc.ResetPassword(1, ResetPasswordRequest{Username: "admin", Password: "short"}); codeOf(err) != errcode.BadRequest {
		t.Fatalf("short password: %v", err)
	}
	if err := svc.ResetPassword(1, ResetPasswordRequest{Username: "ghost", Password: "long-enough"}); codeOf(err) != errcode.NotFound {
		t.Fatalf("unknown user: %v", err)
	}
	if err := svc.ResetPassword(1, ResetPasswordRequest{Username: "admin", Password: "long-enough"}); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(repo.hashes["1/admin"]), []byte("long-enough")) != nil {
		t.Fatal("password not reset")
	}
}
