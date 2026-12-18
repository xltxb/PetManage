package integration

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
	"pawprint/backend/internal/pkg/secretbox"
)

// Service manages tenants' third-party credentials.
type Service struct {
	repo Repository
	box  *secretbox.Box
	now  func() time.Time
}

func NewService(repo Repository, box *secretbox.Box) *Service {
	return &Service{repo: repo, box: box, now: time.Now}
}

// List returns every kind for the tenant, configured or not, without secrets.
func (s *Service) List(tenantID int64) ([]View, error) {
	rows, err := s.repo.List(tenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	byKind := map[string]Integration{}
	for _, r := range rows {
		byKind[r.Kind] = r
	}
	views := make([]View, 0, len(Kinds))
	for _, kind := range Kinds {
		v := View{Kind: kind, Extra: map[string]string{}}
		if r, ok := byKind[kind]; ok {
			if r.AppID != nil {
				v.AppID = *r.AppID
			}
			v.SecretSet = len(r.SecretEnc) > 0
			_ = json.Unmarshal([]byte(r.Extra), &v.Extra)
			updated := r.UpdatedAt
			v.UpdatedAt = &updated
		}
		views = append(views, v)
	}
	return views, nil
}

// Save stores the tenant's credentials for kind. An empty secret keeps the
// stored one.
func (s *Service) Save(tenantID int64, kind string, req SaveRequest) (*View, error) {
	if !validKind(kind) {
		return nil, apperr.NotFound("不支持的配置类型")
	}
	appID := strings.TrimSpace(req.AppID)
	if appID == "" {
		return nil, apperr.BadRequest("请填写 AppID")
	}
	existing, err := s.repo.Get(tenantID, kind)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.Internal(err)
	}
	row := &Integration{TenantID: tenantID, Kind: kind, AppID: &appID, Extra: "{}", UpdatedAt: s.now().UTC()}
	if existing != nil {
		row.SecretEnc = existing.SecretEnc
	}
	if secret := strings.TrimSpace(req.Secret); secret != "" {
		sealed, err := s.box.Seal(secret)
		if errors.Is(err, secretbox.ErrNoKey) {
			return nil, apperr.BadRequest("服务器未配置 TENANT_SECRET_KEY，无法保存密钥")
		}
		if err != nil {
			return nil, apperr.Internal(err)
		}
		row.SecretEnc = sealed
	}
	if req.Extra != nil {
		data, _ := json.Marshal(req.Extra)
		row.Extra = string(data)
	}
	if err := s.repo.Upsert(row); err != nil {
		if strings.Contains(err.Error(), "uq_tenant_integrations_app") {
			return nil, apperr.New(errcode.ResourceConflict, "该小程序 AppID 已被其他商户使用")
		}
		return nil, apperr.Internal(err)
	}
	views, err := s.List(tenantID)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.Kind == kind {
			return &v, nil
		}
	}
	return nil, apperr.Internal(errors.New("saved integration not found"))
}

// Credentials returns the tenant's app ID and decrypted secret for kind;
// ok is false when either is missing.
func (s *Service) Credentials(tenantID int64, kind string) (appID, secret string, ok bool, err error) {
	row, err := s.repo.Get(tenantID, kind)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	if row.AppID == nil || *row.AppID == "" || len(row.SecretEnc) == 0 {
		return "", "", false, nil
	}
	plain, err := s.box.Open(row.SecretEnc)
	if err != nil {
		return "", "", false, fmt.Errorf("%s credentials of tenant %d: %w", kind, tenantID, err)
	}
	return *row.AppID, plain, true, nil
}

// Configured reports whether the tenant has an app ID and a secret for kind.
func (s *Service) Configured(tenantID int64, kind string) bool {
	row, err := s.repo.Get(tenantID, kind)
	return err == nil && row.AppID != nil && *row.AppID != "" && len(row.SecretEnc) > 0
}

// TenantByAppID finds the active tenant that registered appID for kind.
// An unknown app ID is NotFound.
func (s *Service) TenantByAppID(kind, appID string) (int64, error) {
	id, err := s.repo.FindTenantByAppID(kind, appID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, apperr.NotFound("小程序未登记")
	}
	if err != nil {
		return 0, apperr.Internal(err)
	}
	return id, nil
}

// EnvCredentials are credentials found in the old environment variables.
type EnvCredentials struct {
	Kind   string
	AppID  string
	Secret string
	Extra  map[string]string
}

// ImportFromEnv copies credentials from the environment into the named
// tenant, once: a kind the tenant has already configured is left alone.
// It returns the kinds it imported.
func (s *Service) ImportFromEnv(tenantCode string, creds []EnvCredentials) ([]string, error) {
	var todo []EnvCredentials
	for _, c := range creds {
		if c.AppID != "" && c.Secret != "" {
			todo = append(todo, c)
		}
	}
	if len(todo) == 0 || tenantCode == "" {
		return nil, nil
	}
	if !s.box.HasKey() {
		return nil, errors.New("WeChat/SMS credentials are set in the environment but TENANT_SECRET_KEY is not, so they were not imported")
	}
	tenantID, err := s.repo.FindTenantIDByCode(tenantCode)
	if err != nil {
		return nil, fmt.Errorf("tenant %q: %w", tenantCode, err)
	}
	var done []string
	for _, c := range todo {
		if _, err := s.repo.Get(tenantID, c.Kind); err == nil {
			continue
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return done, err
		}
		if _, err := s.Save(tenantID, c.Kind, SaveRequest{AppID: c.AppID, Secret: c.Secret, Extra: c.Extra}); err != nil {
			return done, fmt.Errorf("import %s: %v", c.Kind, err)
		}
		done = append(done, c.Kind)
	}
	return done, nil
}

// Extra returns the tenant's non-secret settings for kind (empty when
// unset), such as message template IDs.
func (s *Service) Extra(tenantID int64, kind string) (map[string]string, error) {
	out := map[string]string{}
	row, err := s.repo.Get(tenantID, kind)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(row.Extra), &out)
	return out, nil
}

// TenantByCode finds a tenant by its code (gorm.ErrRecordNotFound if none).
func (s *Service) TenantByCode(code string) (int64, error) {
	return s.repo.FindTenantIDByCode(code)
}
