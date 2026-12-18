package org

import (
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// fakeRepo: stores 1 (旗舰店) and 2 (分店). Users:
// 1 boss: super_admin in both; 2 mgr: store_manager in 1; 3 desk: front_desk
// in 1 and staff in 2; 4 other: front_desk in 2 only.
type fakeRepo struct {
	stores    []StoreView
	staff     []StaffView
	hashes    map[int64]string
	lastOnly  int64
	nextStore int64
	nextUser  int64
}

func newFakeRepo() *fakeRepo {
	r := func(store int64, role string) StaffRole {
		names := map[int64]string{1: "旗舰店", 2: "分店"}
		return StaffRole{StoreID: store, StoreName: names[store], Role: role, RoleName: roleNames[role]}
	}
	return &fakeRepo{
		stores: []StoreView{{ID: 1, Code: "FLAG", Name: "旗舰店", Status: 1}, {ID: 2, Code: "B2", Name: "分店", Status: 1}},
		staff: []StaffView{
			{ID: 1, Username: "boss", Status: 1, Roles: []StaffRole{r(1, RoleSuperAdmin), r(2, RoleSuperAdmin)}},
			{ID: 2, Username: "mgr", Status: 1, Roles: []StaffRole{r(1, RoleStoreManager)}},
			{ID: 3, Username: "desk", Status: 1, Roles: []StaffRole{r(1, RoleFrontDesk), r(2, RoleStaff)}},
			{ID: 4, Username: "other", Status: 1, Roles: []StaffRole{r(2, RoleFrontDesk)}},
		},
		hashes:    map[int64]string{},
		nextStore: 3,
		nextUser:  5,
	}
}

func (f *fakeRepo) ListStores(int64) ([]StoreView, error) {
	return append([]StoreView{}, f.stores...), nil
}

func (f *fakeRepo) CreateStore(_ int64, req StoreRequest) (int64, error) {
	for _, s := range f.stores {
		if s.Code == req.Code {
			return 0, errStoreCodeTaken
		}
	}
	id := f.nextStore
	f.nextStore++
	f.stores = append(f.stores, StoreView{ID: id, Code: req.Code, Name: req.Name, Status: 1})
	return id, nil
}

func (f *fakeRepo) UpdateStore(_ int64, id int64, req StoreRequest) (bool, error) {
	for i := range f.stores {
		if f.stores[i].ID == id {
			f.stores[i].Name, f.stores[i].Status = req.Name, req.Status
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeRepo) ListStaff(int64) ([]StaffView, error) {
	out := make([]StaffView, len(f.staff))
	for i, v := range f.staff {
		v.Roles = append([]StaffRole{}, v.Roles...)
		out[i] = v
	}
	return out, nil
}

func (f *fakeRepo) roles(roles []RoleAssignment) []StaffRole {
	var out []StaffRole
	for _, a := range roles {
		out = append(out, StaffRole{StoreID: a.StoreID, Role: a.Role})
	}
	return out
}

func (f *fakeRepo) CreateStaff(_ int64, req CreateStaffRequest, hash string) (int64, error) {
	for _, v := range f.staff {
		if v.Username == req.Username {
			return 0, errUsernameTaken
		}
	}
	id := f.nextUser
	f.nextUser++
	f.staff = append(f.staff, StaffView{ID: id, Username: req.Username, DisplayName: req.DisplayName, Status: 1, Roles: f.roles(req.Roles)})
	f.hashes[id] = hash
	return id, nil
}

func (f *fakeRepo) find(id int64) *StaffView {
	for i := range f.staff {
		if f.staff[i].ID == id {
			return &f.staff[i]
		}
	}
	return nil
}

func (f *fakeRepo) UpdateStaff(_ int64, id int64, req UpdateStaffRequest) (bool, error) {
	v := f.find(id)
	if v == nil {
		return false, nil
	}
	v.DisplayName, v.Status = req.DisplayName, req.Status
	return true, nil
}

func (f *fakeRepo) ReplaceRoles(_ int64, userID, onlyStore int64, roles []RoleAssignment) error {
	f.lastOnly = onlyStore
	v := f.find(userID)
	var kept []StaffRole
	for _, r := range v.Roles {
		if onlyStore > 0 && r.StoreID != onlyStore {
			kept = append(kept, r)
		}
	}
	v.Roles = append(kept, f.roles(roles)...)
	return nil
}

func (f *fakeRepo) SetPassword(_ int64, userID int64, hash string) (bool, error) {
	f.hashes[userID] = hash
	return true, nil
}

var (
	admin   = Actor{TenantID: 1, UserID: 1, StoreID: 1, Role: RoleSuperAdmin}
	manager = Actor{TenantID: 1, UserID: 2, StoreID: 1, Role: RoleStoreManager}
)

func newSvc() (*Service, *fakeRepo) {
	repo := newFakeRepo()
	s := NewService(repo)
	s.cost = bcrypt.MinCost
	return s, repo
}

func code(err error) int {
	var ae *apperr.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return 0
}

func TestManagerSeesOnlyOwnStoreStaff(t *testing.T) {
	svc, _ := newSvc()
	list, err := svc.ListStaff(manager)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Username != "desk" {
		t.Fatalf("manager sees %+v, want only desk", list)
	}
	if len(list[0].Roles) != 1 || list[0].Roles[0].StoreID != 1 {
		t.Fatalf("manager sees roles in other stores: %+v", list[0].Roles)
	}
	all, _ := svc.ListStaff(admin)
	if len(all) != 4 {
		t.Fatalf("admin sees %d users, want 4", len(all))
	}
	if roles := svc.AssignableRoles(manager); len(roles) != 3 {
		t.Fatalf("manager may assign %v", roles)
	}
}

func TestManagerCannotTouchOthers(t *testing.T) {
	svc, _ := newSvc()
	for _, id := range []int64{1, 2, 4, 99} { // admin, self (manager), other store, missing
		if _, err := svc.UpdateStaff(manager, id, UpdateStaffRequest{DisplayName: "x", Status: 1}); code(err) != errcode.NotFound {
			t.Errorf("manager updating user %d: %v, want not found", id, err)
		}
		if err := svc.ResetPassword(manager, id, PasswordRequest{Password: "12345678"}); code(err) != errcode.NotFound {
			t.Errorf("manager resetting user %d: %v, want not found", id, err)
		}
	}
	if err := svc.ResetPassword(manager, 3, PasswordRequest{Password: "12345678"}); err != nil {
		t.Fatalf("manager resetting own staff: %v", err)
	}
}

func TestManagerCreatesOnlyLimitedRolesInOwnStore(t *testing.T) {
	svc, _ := newSvc()
	base := CreateStaffRequest{Username: "new", Password: "12345678"}
	for name, roles := range map[string][]RoleAssignment{
		"admin role":   {{StoreID: 1, Role: RoleSuperAdmin}},
		"manager role": {{StoreID: 1, Role: RoleStoreManager}},
		"other store":  {{StoreID: 2, Role: RoleFrontDesk}},
		"two stores":   {{StoreID: 1, Role: RoleFrontDesk}, {StoreID: 2, Role: RoleStaff}},
	} {
		req := base
		req.Roles = roles
		if _, err := svc.CreateStaff(manager, req); code(err) != errcode.Forbidden {
			t.Errorf("%s: %v, want forbidden", name, err)
		}
	}
	req := base
	req.Roles = []RoleAssignment{{StoreID: 1, Role: RoleStaff}}
	v, err := svc.CreateStaff(manager, req)
	if err != nil || v.Username != "new" || v.DisplayName != "new" {
		t.Fatalf("create: %+v %v", v, err)
	}
	if _, err := svc.CreateStaff(manager, req); code(err) != errcode.ResourceConflict {
		t.Fatalf("duplicate username: %v", err)
	}
}

func TestCreateStaffValidates(t *testing.T) {
	svc, _ := newSvc()
	for name, req := range map[string]CreateStaffRequest{
		"bad username":   {Username: "has space", Password: "12345678", Roles: []RoleAssignment{{StoreID: 1, Role: RoleStaff}}},
		"short password": {Username: "u", Password: "1234567", Roles: []RoleAssignment{{StoreID: 1, Role: RoleStaff}}},
		"no roles":       {Username: "u", Password: "12345678"},
		"same store":     {Username: "u", Password: "12345678", Roles: []RoleAssignment{{StoreID: 1, Role: RoleStaff}, {StoreID: 1, Role: RoleFinance}}},
		"bad role":       {Username: "u", Password: "12345678", Roles: []RoleAssignment{{StoreID: 1, Role: "god"}}},
	} {
		if _, err := svc.CreateStaff(admin, req); code(err) != errcode.BadRequest {
			t.Errorf("%s: %v, want bad request", name, err)
		}
	}
	if _, err := svc.CreateStaff(admin, CreateStaffRequest{Username: "u", Password: "12345678",
		Roles: []RoleAssignment{{StoreID: 77, Role: RoleStaff}}}); code(err) != errcode.NotFound {
		t.Fatalf("unknown store: %v", err)
	}
}

func TestManagerRoleChangeTouchesOnlyCurrentStore(t *testing.T) {
	svc, repo := newSvc()
	v, err := svc.SetRoles(manager, 3, RolesRequest{Roles: []RoleAssignment{{StoreID: 1, Role: RoleFinance}}})
	if err != nil {
		t.Fatal(err)
	}
	if repo.lastOnly != 1 || len(v.Roles) != 1 || v.Roles[0].Role != RoleFinance {
		t.Fatalf("roles seen %+v, only store %d", v.Roles, repo.lastOnly)
	}
	if got := repo.find(3).Roles; len(got) != 2 {
		t.Fatalf("desk's role in store 2 was lost: %+v", got)
	}
}

func TestAdminSafeguards(t *testing.T) {
	svc, _ := newSvc()
	if _, err := svc.UpdateStaff(admin, 1, UpdateStaffRequest{Status: 2}); code(err) != errcode.BadRequest {
		t.Fatalf("disable self: %v", err)
	}
	if _, err := svc.SetRoles(admin, 1, RolesRequest{Roles: []RoleAssignment{{StoreID: 1, Role: RoleStoreManager}}}); code(err) != errcode.BadRequest {
		t.Fatalf("drop own admin role in current store: %v", err)
	}
	// Another admin acting on boss (the only active admin) cannot remove the last one.
	other := Actor{TenantID: 1, UserID: 3, StoreID: 2, Role: RoleSuperAdmin}
	if _, err := svc.UpdateStaff(other, 1, UpdateStaffRequest{Status: 2}); code(err) != errcode.BadRequest {
		t.Fatalf("disable the last admin: %v", err)
	}
	if _, err := svc.SetRoles(other, 1, RolesRequest{Roles: []RoleAssignment{{StoreID: 1, Role: RoleStaff}}}); code(err) != errcode.BadRequest {
		t.Fatalf("demote the last admin: %v", err)
	}
	if _, err := svc.SetRoles(admin, 3, RolesRequest{}); code(err) != errcode.BadRequest {
		t.Fatalf("admin removing every role: %v", err)
	}
}

func TestStores(t *testing.T) {
	svc, _ := newSvc()
	v, err := svc.CreateStore(admin, StoreRequest{Code: "N3", Name: " 新店 "})
	if err != nil || v.Name != "新店" {
		t.Fatalf("create store: %+v %v", v, err)
	}
	if _, err := svc.CreateStore(admin, StoreRequest{Code: "N3", Name: "x"}); code(err) != errcode.ResourceConflict {
		t.Fatalf("duplicate code: %v", err)
	}
	if _, err := svc.CreateStore(admin, StoreRequest{Code: "bad code", Name: "x"}); code(err) != errcode.BadRequest {
		t.Fatalf("bad code: %v", err)
	}
	if _, err := svc.UpdateStore(admin, 1, StoreRequest{Name: "旗舰店", Status: 2}); code(err) != errcode.BadRequest {
		t.Fatalf("disable current store: %v", err)
	}
	if _, err := svc.UpdateStore(admin, 2, StoreRequest{Name: "分店", Status: 2}); err != nil {
		t.Fatalf("disable another store: %v", err)
	}
	if _, err := svc.UpdateStore(admin, 3, StoreRequest{Name: "新店", Status: 2}); err != nil {
		t.Fatalf("disable store 3: %v", err)
	}
	// Store 1 is now the only active one (and the current one); from "all stores" scope:
	all := Actor{TenantID: 1, UserID: 1, StoreID: 0, Role: RoleSuperAdmin}
	if _, err := svc.UpdateStore(all, 1, StoreRequest{Name: "旗舰店", Status: 2}); code(err) != errcode.BadRequest {
		t.Fatalf("disable the last active store: %v", err)
	}
	if _, err := svc.UpdateStore(admin, 404, StoreRequest{Name: "x", Status: 1}); code(err) != errcode.NotFound {
		t.Fatalf("unknown store: %v", err)
	}
}
