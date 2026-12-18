package org

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

var (
	storeCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	usernamePattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// Service runs store and staff management for one request.
type Service struct {
	repo Repository
	cost int
}

func NewService(repo Repository) *Service { return &Service{repo: repo, cost: bcrypt.DefaultCost} }

func errStaffNotFound() error    { return apperr.NotFound("员工不存在") }
func errStoreNotFound() error    { return apperr.NotFound("门店不存在") }
func forbidden(msg string) error { return apperr.New(errcode.Forbidden, msg) }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (a Actor) isAdmin() bool { return a.Role == RoleSuperAdmin }

// --------------------------------------------------------------- stores

func validateStore(req *StoreRequest, creating bool) error {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Address = strings.TrimSpace(req.Address)
	switch {
	case creating && !storeCodePattern.MatchString(req.Code):
		return apperr.BadRequest("门店编码为 1-32 位字母、数字、- 或 _")
	case req.Name == "" || utf8.RuneCountInString(req.Name) > 64:
		return apperr.BadRequest("请填写门店名称（最多 64 字）")
	case utf8.RuneCountInString(req.Phone) > 20:
		return apperr.BadRequest("电话最多 20 位")
	case utf8.RuneCountInString(req.Address) > 255:
		return apperr.BadRequest("地址最多 255 字")
	case !creating && req.Status != 1 && req.Status != 2:
		return apperr.BadRequest("无效的门店状态")
	}
	return nil
}

func (s *Service) ListStores(a Actor) ([]StoreView, error) {
	stores, err := s.repo.ListStores(a.TenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return stores, nil
}

func (s *Service) findStore(a Actor, id int64) (*StoreView, error) {
	stores, err := s.repo.ListStores(a.TenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	for i := range stores {
		if stores[i].ID == id {
			return &stores[i], nil
		}
	}
	return nil, errStoreNotFound()
}

// CreateStore adds a store with default room types and settings; every
// 商户管理员 also gets it.
func (s *Service) CreateStore(a Actor, req StoreRequest) (*StoreView, error) {
	if err := validateStore(&req, true); err != nil {
		return nil, err
	}
	id, err := s.repo.CreateStore(a.TenantID, req)
	if errors.Is(err, errStoreCodeTaken) {
		return nil, apperr.New(errcode.ResourceConflict, "门店编码已存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return s.findStore(a, id)
}

// UpdateStore changes a store's name, contact details and status.
func (s *Service) UpdateStore(a Actor, id int64, req StoreRequest) (*StoreView, error) {
	if err := validateStore(&req, false); err != nil {
		return nil, err
	}
	stores, err := s.repo.ListStores(a.TenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	var target *StoreView
	active := 0
	for i := range stores {
		if stores[i].Status == 1 {
			active++
		}
		if stores[i].ID == id {
			target = &stores[i]
		}
	}
	if target == nil {
		return nil, errStoreNotFound()
	}
	if req.Status == 2 && target.Status == 1 {
		if id == a.StoreID {
			return nil, apperr.BadRequest("不能停用当前所在的门店")
		}
		if active <= 1 {
			return nil, apperr.BadRequest("至少要保留一家营业中的门店")
		}
	}
	if _, err := s.repo.UpdateStore(a.TenantID, id, req); err != nil {
		return nil, apperr.Internal(err)
	}
	return s.findStore(a, id)
}

// ---------------------------------------------------------------- staff

// AssignableRoles are the roles the actor may grant.
func (s *Service) AssignableRoles(a Actor) []RoleOption {
	codes := managerRoles
	if a.isAdmin() {
		codes = allRoles
	}
	out := make([]RoleOption, 0, len(codes))
	for _, c := range codes {
		out = append(out, RoleOption{Code: c, Name: roleNames[c]})
	}
	return out
}

func hasRole(v StaffView, role string) bool {
	for _, r := range v.Roles {
		if r.Role == role {
			return true
		}
	}
	return false
}

func roleIn(v StaffView, storeID int64) string {
	for _, r := range v.Roles {
		if r.StoreID == storeID {
			return r.Role
		}
	}
	return ""
}

// manageable: a 商户管理员 manages everyone in the tenant; a 店长 only
// front desk, service and finance staff of the current store who are not
// 商户管理员 anywhere.
func manageable(a Actor, v StaffView) bool {
	if a.isAdmin() {
		return true
	}
	if a.Role != RoleStoreManager || a.StoreID == 0 {
		return false
	}
	return contains(managerRoles, roleIn(v, a.StoreID)) && !hasRole(v, RoleSuperAdmin)
}

// asSeenBy limits a 店长's view to the current store's role.
func asSeenBy(a Actor, v StaffView) StaffView {
	if a.isAdmin() {
		return v
	}
	var roles []StaffRole
	for _, r := range v.Roles {
		if r.StoreID == a.StoreID {
			roles = append(roles, r)
		}
	}
	if roles == nil {
		roles = []StaffRole{}
	}
	v.Roles = roles
	return v
}

func (s *Service) ListStaff(a Actor) ([]StaffView, error) {
	all, err := s.repo.ListStaff(a.TenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	out := []StaffView{}
	for _, v := range all {
		if manageable(a, v) {
			out = append(out, asSeenBy(a, v))
		}
	}
	return out, nil
}

// target finds a user the actor may manage; anyone else is "not found".
func (s *Service) target(a Actor, id int64) (*StaffView, []StaffView, error) {
	all, err := s.repo.ListStaff(a.TenantID)
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	for i := range all {
		if all[i].ID == id {
			if !manageable(a, all[i]) {
				break
			}
			return &all[i], all, nil
		}
	}
	return nil, nil, errStaffNotFound()
}

func (s *Service) view(a Actor, id int64) (*StaffView, error) {
	all, err := s.repo.ListStaff(a.TenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	for _, v := range all {
		if v.ID == id {
			seen := asSeenBy(a, v)
			return &seen, nil
		}
	}
	return nil, errStaffNotFound()
}

// checkRoles validates role assignments against the actor's rights and the
// tenant's stores.
func (s *Service) checkRoles(a Actor, roles []RoleAssignment) error {
	stores, err := s.repo.ListStores(a.TenantID)
	if err != nil {
		return apperr.Internal(err)
	}
	known := map[int64]bool{}
	for _, st := range stores {
		known[st.ID] = true
	}
	seen := map[int64]bool{}
	for _, r := range roles {
		if !known[r.StoreID] {
			return errStoreNotFound()
		}
		if seen[r.StoreID] {
			return apperr.BadRequest("每家门店只能授一个角色")
		}
		seen[r.StoreID] = true
		if !contains(allRoles, r.Role) {
			return apperr.BadRequest("无效的角色")
		}
		if !a.isAdmin() && (r.StoreID != a.StoreID || !contains(managerRoles, r.Role)) {
			return forbidden("店长只能为本店授予前台、服务人员或财务角色")
		}
	}
	return nil
}

// activeAdmins counts active users who are 商户管理员 somewhere.
func activeAdmins(all []StaffView) map[int64]bool {
	out := map[int64]bool{}
	for _, v := range all {
		if v.Status == 1 && hasRole(v, RoleSuperAdmin) {
			out[v.ID] = true
		}
	}
	return out
}

func checkPassword(p string) error {
	if utf8.RuneCountInString(p) < 8 {
		return apperr.BadRequest("密码至少 8 位")
	}
	return nil
}

func normalizeStaff(name, phone *string, fallback string) error {
	*name = strings.TrimSpace(*name)
	*phone = strings.TrimSpace(*phone)
	if *name == "" {
		*name = fallback
	}
	switch {
	case utf8.RuneCountInString(*name) > 64:
		return apperr.BadRequest("姓名最多 64 字")
	case utf8.RuneCountInString(*phone) > 20:
		return apperr.BadRequest("手机号最多 20 位")
	}
	return nil
}

func (s *Service) CreateStaff(a Actor, req CreateStaffRequest) (*StaffView, error) {
	req.Username = strings.TrimSpace(req.Username)
	if !usernamePattern.MatchString(req.Username) {
		return nil, apperr.BadRequest("用户名为 1-64 位字母、数字、.、_ 或 -")
	}
	if err := normalizeStaff(&req.DisplayName, &req.Phone, req.Username); err != nil {
		return nil, err
	}
	if err := checkPassword(req.Password); err != nil {
		return nil, err
	}
	if len(req.Roles) == 0 {
		return nil, apperr.BadRequest("请至少授权一家门店")
	}
	if err := s.checkRoles(a, req.Roles); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.cost)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	id, err := s.repo.CreateStaff(a.TenantID, req, string(hash))
	switch {
	case errors.Is(err, errUsernameTaken):
		return nil, apperr.New(errcode.ResourceConflict, "用户名已存在")
	case errors.Is(err, errPhoneTaken):
		return nil, apperr.New(errcode.ResourceConflict, "手机号已被其他员工使用")
	case err != nil:
		return nil, apperr.Internal(err)
	}
	return s.view(a, id)
}

func (s *Service) UpdateStaff(a Actor, id int64, req UpdateStaffRequest) (*StaffView, error) {
	t, all, err := s.target(a, id)
	if err != nil {
		return nil, err
	}
	if err := normalizeStaff(&req.DisplayName, &req.Phone, t.DisplayName); err != nil {
		return nil, err
	}
	if req.Status != 1 && req.Status != 2 {
		return nil, apperr.BadRequest("无效的员工状态")
	}
	if req.Status == 2 && t.Status == 1 {
		if id == a.UserID {
			return nil, apperr.BadRequest("不能停用自己")
		}
		if admins := activeAdmins(all); admins[id] && len(admins) <= 1 {
			return nil, apperr.BadRequest("至少要保留一名在职的商户管理员")
		}
	}
	if _, err := s.repo.UpdateStaff(a.TenantID, id, req); err != nil {
		if errors.Is(err, errPhoneTaken) {
			return nil, apperr.New(errcode.ResourceConflict, "手机号已被其他员工使用")
		}
		return nil, apperr.Internal(err)
	}
	return s.view(a, id)
}

// SetRoles replaces a user's roles: all of them for a 商户管理员, only the
// current store's role for a 店长.
func (s *Service) SetRoles(a Actor, id int64, req RolesRequest) (*StaffView, error) {
	_, all, err := s.target(a, id)
	if err != nil {
		return nil, err
	}
	if err := s.checkRoles(a, req.Roles); err != nil {
		return nil, err
	}
	onlyStore := int64(0)
	if a.isAdmin() {
		if len(req.Roles) == 0 {
			return nil, apperr.BadRequest("请至少授权一家门店")
		}
		keepsAdmin := false
		keepsOwnStore := false
		for _, r := range req.Roles {
			keepsAdmin = keepsAdmin || r.Role == RoleSuperAdmin
			keepsOwnStore = keepsOwnStore || (r.StoreID == a.StoreID && r.Role == RoleSuperAdmin)
		}
		if id == a.UserID && a.StoreID != 0 && !keepsOwnStore {
			return nil, apperr.BadRequest("不能移除自己当前门店的管理员身份")
		}
		if admins := activeAdmins(all); admins[id] && !keepsAdmin && len(admins) <= 1 {
			return nil, apperr.BadRequest("至少要保留一名在职的商户管理员")
		}
	} else {
		if len(req.Roles) > 1 {
			return nil, forbidden("店长只能为本店授予前台、服务人员或财务角色")
		}
		onlyStore = a.StoreID
	}
	if err := s.repo.ReplaceRoles(a.TenantID, id, onlyStore, req.Roles); err != nil {
		return nil, apperr.Internal(err)
	}
	return s.view(a, id)
}

func (s *Service) ResetPassword(a Actor, id int64, req PasswordRequest) error {
	if _, _, err := s.target(a, id); err != nil {
		return err
	}
	if err := checkPassword(req.Password); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.cost)
	if err != nil {
		return apperr.Internal(err)
	}
	if _, err := s.repo.SetPassword(a.TenantID, id, string(hash)); err != nil {
		return apperr.Internal(err)
	}
	return nil
}
