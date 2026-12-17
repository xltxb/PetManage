package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// Service handles authentication business logic.
type Service struct {
	repo              Repository
	accessSecret      string
	refreshSecret     string
	defaultTenantCode string
}

// Option configures a Service.
type Option func(*Service)

// WithDefaultTenant sets the tenant used when a login names none, so that
// a single-merchant installation keeps working without tenant codes.
func WithDefaultTenant(code string) Option {
	return func(s *Service) { s.defaultTenantCode = code }
}

func NewService(repo Repository, accessSecret, refreshSecret string, opts ...Option) *Service {
	s := &Service{
		repo:          repo,
		accessSecret:  accessSecret,
		refreshSecret: refreshSecret,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// AccessClaims for access tokens.
type AccessClaims struct {
	jwt.RegisteredClaims
	UserID   int64  `json:"uid"`
	TenantID int64  `json:"tid"`
	StoreID  int64  `json:"store_id"`
	Role     string `json:"role"`
}

// RefreshClaims for refresh tokens.
type RefreshClaims struct {
	jwt.RegisteredClaims
	UserID   int64 `json:"uid"`
	TenantID int64 `json:"tid"`
}

// errBadCredentials is the one answer for an unknown tenant, an unknown
// user and a wrong password, so that none of them can be probed.
func errBadCredentials() error { return apperr.Unauthorized("商户编码、用户名或密码错误") }

// Login authenticates a user of the named tenant and returns tokens with
// store access list. An empty tenantCode means the default tenant.
func (s *Service) Login(tenantCode, username, password string) (*LoginResponse, error) {
	if tenantCode == "" {
		tenantCode = s.defaultTenantCode
	}
	if tenantCode == "" {
		return nil, apperr.BadRequest("请填写商户编码")
	}
	tenant, err := s.repo.FindTenantByCode(tenantCode)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errBadCredentials()
		}
		return nil, apperr.Internal(err)
	}

	user, err := s.repo.FindUserByUsername(tenant.ID, username)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errBadCredentials()
		}
		return nil, apperr.Internal(err)
	}

	if user.LockedUntil != nil {
		if user.LockedUntil.After(time.Now().UTC()) {
			return nil, apperr.Unauthorized("账号已锁定，请10分钟后再试")
		}
		// The lock has expired: start counting failures from zero again,
		// otherwise a single typo would re-lock the account at once.
		if err := s.repo.ResetFailedLogin(user.ID); err != nil {
			return nil, apperr.Internal(err)
		}
		user.FailedLoginCount = 0
		user.LockedUntil = nil
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		var lockedUntil *time.Time
		if user.FailedLoginCount+1 >= 5 {
			until := time.Now().UTC().Add(10 * time.Minute)
			lockedUntil = &until
		}
		_ = s.repo.IncrementFailedLogin(user.ID, lockedUntil)
		return nil, errBadCredentials()
	}

	_ = s.repo.ResetFailedLogin(user.ID)

	// Said only after the password checked out, so it reveals nothing to
	// someone guessing tenant codes.
	if tenant.Status != TenantActive {
		return nil, errTenantDisabled()
	}

	stores, err := s.repo.FindUserStores(user.ID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(stores) == 0 {
		return nil, apperr.Forbidden("未分配到任何门店")
	}

	return s.issueLoginTokens(tenant, user, stores)
}

func errTenantDisabled() error {
	return apperr.New(errcode.TenantDisabled, "商户已停用，请联系平台")
}

// issueLoginTokens scopes a new token pair to the user's last-used store
// when they still have access to it, else to their first store.
func (s *Service) issueLoginTokens(tenant *Tenant, user *User, stores []StoreInfo) (*LoginResponse, error) {
	current := stores[0]
	if user.LastStoreID != nil {
		for _, st := range stores {
			if st.ID == *user.LastStoreID {
				current = st
				break
			}
		}
	}

	access, err := s.issueAccess(tenant.ID, user.ID, current.ID, current.Role)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	refresh, err := s.issueRefresh(tenant.ID, user.ID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	return &LoginResponse{
		AccessToken:    access,
		RefreshToken:   refresh,
		Stores:         stores,
		CurrentStoreID: current.ID,
		Tenant:         TenantInfo{ID: tenant.ID, Code: tenant.Code, Name: tenant.Name},
	}, nil
}

// RefreshToken validates a refresh token and issues new tokens.
func (s *Service) RefreshToken(refreshToken string) (*LoginResponse, error) {
	claims := &RefreshClaims{}
	token, err := jwt.ParseWithClaims(refreshToken, claims,
		func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return []byte(s.refreshSecret), nil
		})
	// Tokens issued before multi-tenancy carry no tenant: log in again.
	if err != nil || !token.Valid || claims.TenantID == 0 {
		return nil, apperr.Unauthorized("refresh token 无效或已过期")
	}

	user, err := s.repo.FindUserByID(claims.UserID)
	if err != nil || user.TenantID != claims.TenantID {
		return nil, apperr.Unauthorized("用户已禁用或不存在")
	}
	tenant, err := s.repo.FindTenantByID(claims.TenantID)
	if err != nil {
		return nil, apperr.Unauthorized("用户已禁用或不存在")
	}
	if tenant.Status != TenantActive {
		return nil, errTenantDisabled()
	}

	stores, err := s.repo.FindUserStores(user.ID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if len(stores) == 0 {
		return nil, apperr.Forbidden("未分配到任何门店")
	}

	return s.issueLoginTokens(tenant, user, stores)
}

// SwitchStore validates the user has access to the target store, which
// must be in the user's tenant, and issues new scoped tokens.
func (s *Service) SwitchStore(tenantID, userID, storeID int64) (*SwitchStoreResponse, error) {
	usr, err := s.repo.FindUserStoreRole(userID, storeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.New(errcode.StoreForbidden, "无该门店访问权限")
		}
		return nil, apperr.Internal(err)
	}

	access, err := s.issueAccess(tenantID, userID, storeID, usr.Role.Code)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	refresh, err := s.issueRefresh(tenantID, userID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	_ = s.repo.UpdateLastStore(userID, storeID)

	return &SwitchStoreResponse{
		AccessToken:  access,
		RefreshToken: refresh,
	}, nil
}

// GetPermissions returns the permission codes for a user in a store.
func (s *Service) GetPermissions(userID, storeID int64) ([]string, error) {
	return s.repo.FindUserPermissions(userID, storeID)
}

// VerifyStoreAccess checks a user has a role in the given store.
func (s *Service) VerifyStoreAccess(userID, storeID int64) (*StoreInfo, error) {
	usr, err := s.repo.FindUserStoreRole(userID, storeID)
	if err != nil {
		return nil, apperr.New(errcode.StoreForbidden, "无该门店访问权限")
	}
	return &StoreInfo{
		ID:   storeID,
		Name: "",
		Role: usr.Role.Code,
	}, nil
}

// TenantActive reports whether the tenant exists and is not disabled.
func (s *Service) TenantActive(tenantID int64) (bool, error) {
	t, err := s.repo.FindTenantByID(tenantID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return t.Status == TenantActive, nil
}

// ParseAccessToken validates and returns access token claims.
func (s *Service) ParseAccessToken(tokenStr string) (*AccessClaims, error) {
	claims := &AccessClaims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims,
		func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return []byte(s.accessSecret), nil
		})
	// Tokens issued before multi-tenancy carry no tenant: refresh or log in.
	if err != nil || !token.Valid || claims.TenantID == 0 {
		return nil, apperr.Unauthorized("access token 无效或已过期")
	}
	return claims, nil
}

func (s *Service) issueAccess(tenantID, userID, storeID int64, role string) (string, error) {
	claims := AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(2 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
		UserID:   userID,
		TenantID: tenantID,
		StoreID:  storeID,
		Role:     role,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.accessSecret))
}

func (s *Service) issueRefresh(tenantID, userID int64) (string, error) {
	claims := RefreshClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(720 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
		UserID:   userID,
		TenantID: tenantID,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.refreshSecret))
}
