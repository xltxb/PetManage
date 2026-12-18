package platform

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

const (
	tokenAudience = "platform"
	tokenTTL      = 8 * time.Hour
	statusActive  = 1
	statusOff     = 2
)

var tenantCodePattern = regexp.MustCompile(`^[a-z0-9_-]{2,32}$`)

// Service runs the platform console.
type Service struct {
	repo   Repository
	secret string
	cost   int
	now    func() time.Time
}

// NewService takes the secret that signs platform tokens; it must differ
// from the staff token secret so neither kind of token works for the other.
func NewService(repo Repository, secret string) *Service {
	return &Service{repo: repo, secret: secret, cost: bcrypt.DefaultCost, now: time.Now}
}

type claims struct {
	jwt.RegisteredClaims
	AdminID  int64  `json:"aid"`
	Username string `json:"username"`
}

// Login signs a platform admin in.
func (s *Service) Login(req LoginRequest) (map[string]string, error) {
	admin, err := s.repo.FindAdmin(strings.TrimSpace(req.Username))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.Unauthorized("用户名或密码错误")
		}
		return nil, apperr.Internal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)) != nil {
		return nil, apperr.Unauthorized("用户名或密码错误")
	}
	now := s.now()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Audience:  jwt.ClaimStrings{tokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
		},
		AdminID:  admin.ID,
		Username: admin.Username,
	}).SignedString([]byte(s.secret))
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return map[string]string{"access": token, "username": admin.Username}, nil
}

// ParseToken checks a platform token and returns the admin's ID.
func (s *Service) ParseToken(tokenStr string) (int64, error) {
	c := &claims{}
	token, err := jwt.ParseWithClaims(tokenStr, c, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.secret), nil
	}, jwt.WithAudience(tokenAudience), jwt.WithExpirationRequired())
	if err != nil || !token.Valid || c.AdminID <= 0 {
		return 0, apperr.Unauthorized("平台登录已失效，请重新登录")
	}
	return c.AdminID, nil
}

func (s *Service) ListTenants() ([]TenantView, error) {
	list, err := s.repo.ListTenants()
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return list, nil
}

func validateCreate(req *CreateTenantRequest) error {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.StoreName = strings.TrimSpace(req.StoreName)
	req.AdminUsername = strings.TrimSpace(req.AdminUsername)
	req.AdminDisplayName = strings.TrimSpace(req.AdminDisplayName)
	switch {
	case !tenantCodePattern.MatchString(req.Code):
		return apperr.BadRequest("商户编码为 2-32 位小写字母、数字、- 或 _")
	case req.Name == "" || utf8.RuneCountInString(req.Name) > 64:
		return apperr.BadRequest("请填写商户名称（最多 64 字）")
	case req.StoreName == "" || utf8.RuneCountInString(req.StoreName) > 64:
		return apperr.BadRequest("请填写首个门店名称（最多 64 字）")
	case req.AdminUsername == "" || utf8.RuneCountInString(req.AdminUsername) > 64:
		return apperr.BadRequest("请填写管理员用户名（最多 64 字）")
	case utf8.RuneCountInString(req.AdminPassword) < 8:
		return apperr.BadRequest("管理员密码至少 8 位")
	case utf8.RuneCountInString(req.AdminDisplayName) > 64:
		return apperr.BadRequest("管理员姓名最多 64 字")
	}
	if req.AdminDisplayName == "" {
		req.AdminDisplayName = req.AdminUsername
	}
	return nil
}

// CreateTenant onboards a tenant: the tenant, its first store, its admin
// (商户管理员 of that store) and default tiers, categories, rooms and settings.
func (s *Service) CreateTenant(req CreateTenantRequest) (*TenantView, error) {
	if err := validateCreate(&req); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.AdminPassword), s.cost)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	id, err := s.repo.CreateTenant(req, string(hash))
	if errors.Is(err, ErrCodeTaken) {
		return nil, apperr.New(errcode.ResourceConflict, "商户编码已存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	view, err := s.repo.GetTenant(id)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return view, nil
}

// SetTenantActive disables or re-enables a tenant.
func (s *Service) SetTenantActive(id int64, active bool) error {
	status := int16(statusOff)
	if active {
		status = statusActive
	}
	ok, err := s.repo.SetTenantStatus(id, status)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.NotFound("商户不存在")
	}
	return nil
}

// ResetPassword sets a tenant user's password and unlocks the account.
func (s *Service) ResetPassword(tenantID int64, req ResetPasswordRequest) error {
	username := strings.TrimSpace(req.Username)
	if username == "" {
		return apperr.BadRequest("请填写用户名")
	}
	if utf8.RuneCountInString(req.Password) < 8 {
		return apperr.BadRequest("新密码至少 8 位")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.cost)
	if err != nil {
		return apperr.Internal(err)
	}
	ok, err := s.repo.ResetPassword(tenantID, username, string(hash))
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.NotFound("用户不存在")
	}
	return nil
}

func parseID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.BadRequest("无效的商户 ID")
	}
	return id, nil
}
