package wx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/appointment"
	"pawprint/backend/internal/module/member"
	"pawprint/backend/internal/pkg/apperr"
)

type AppointmentCreator interface {
	Create(tenantID int64, req appointment.CreateAppointmentRequest) (*appointment.Appointment, error)
}

type appointmentManager interface {
	AppointmentCreator
	GetByID(tenantID, id, storeID int64) (*appointment.Appointment, error)
	Transition(tenantID, id, storeID int64, action string) error
}

type Service struct {
	repo         Repository
	appointments AppointmentCreator
	settings     SettingsProvider
	tokenSecret  string
	integrations Integrations
	exchanger    SessionExchanger
	devLogin     bool
	bindTenant   func(tenantID int64) error

	defaultTenantCode string
	now               func() time.Time
}

// WithTenantBinder is called with the request's tenant as soon as it is
// known, to limit the request's database connection to that tenant
// (row-level security). Until then the connection sees no tenant's rows.
func WithTenantBinder(bind func(tenantID int64) error) Option {
	return func(s *Service) { s.bindTenant = bind }
}

// Integrations is what the mini-program needs from the integration module.
type Integrations interface {
	TenantByAppID(kind, appID string) (int64, error)
	Credentials(tenantID int64, kind string) (appID, secret string, ok bool, err error)
	// Extra is the integration's non-secret settings, such as the
	// subscribe-message template IDs.
	Extra(tenantID int64, kind string) (map[string]string, error)
}

// kindWechatMini matches integration.KindWechatMini.
const kindWechatMini = "wechat_mini"

// WithIntegrations lets the service find a tenant by its mini-program AppID
// and read the tenant's AppSecret.
func WithIntegrations(i Integrations) Option {
	return func(s *Service) { s.integrations = i }
}

// WithSessionExchanger sets how login codes become openids.
func WithSessionExchanger(e SessionExchanger) Option {
	return func(s *Service) { s.exchanger = e }
}

// WithDevLogin allows, outside production, requests without an AppID (the
// tenant then comes from the store) and logins for tenants without a
// configured mini-program (the code is taken as the openid). Never in
// production: anyone could then log in as any customer.

type SettingsProvider interface {
	GetAll(tenantID, storeID int64) (map[string]interface{}, error)
}

type Option func(*Service)

func WithSettings(p SettingsProvider) Option {
	return func(s *Service) {
		s.settings = p
	}
}

func NewService(repo Repository, appointments AppointmentCreator, opts ...Option) *Service {
	s := &Service{repo: repo, appointments: appointments, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func WithDevLogin(allow bool) Option {
	return func(s *Service) { s.devLogin = allow }
}

// errStoreNotFound answers for a missing store and for a store of another
// tenant alike.
func errStoreNotFound() error { return apperr.NotFound("门店不存在") }

// storeTenant returns the tenant that owns the store. Until each tenant has
// its own mini-program (identified by AppID), the store in the request is
// what names the tenant.
func (s *Service) storeTenant(storeID int64) (int64, error) {
	tenantID, err := s.repo.FindStoreTenant(storeID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, errStoreNotFound()
	}
	if err != nil {
		return 0, apperr.Internal(err)
	}
	return tenantID, nil
}

// resolveTenant finds the tenant of a request: the one whose mini-program
// AppID it carries, which must also own the store. Without an AppID only
// development setups fall back to the store's tenant.
func (s *Service) resolveTenant(appID string, storeID int64) (int64, error) {
	storeTenant, err := s.storeTenant(storeID)
	if err != nil {
		return 0, err
	}
	if appID == "" {
		if !s.devLogin {
			return 0, apperr.BadRequest("缺少小程序 AppID（请求头 X-Wx-AppId）")
		}
		return s.bind(storeTenant)
	}
	if s.integrations == nil {
		return 0, apperr.Internal(errors.New("wx: integrations not configured"))
	}
	tenantID, err := s.integrations.TenantByAppID(kindWechatMini, appID)
	if err != nil {
		return 0, err
	}
	if tenantID != storeTenant {
		return 0, errStoreNotFound()
	}
	return s.bind(tenantID)
}

func (s *Service) bind(tenantID int64) (int64, error) {
	if s.bindTenant != nil {
		if err := s.bindTenant(tenantID); err != nil {
			return 0, apperr.Internal(err)
		}
	}
	return tenantID, nil
}

// customerStoreTenant resolves the request's tenant and checks it is the
// customer's own.
func (s *Service) customerStoreTenant(appID string, who CustomerIdentity, storeID int64) (int64, error) {
	tenantID, err := s.resolveTenant(appID, storeID)
	if err != nil {
		return 0, err
	}
	if tenantID != who.TenantID {
		return 0, errStoreNotFound()
	}
	return tenantID, s.liveCustomer(tenantID, who)
}

// liveCustomer refuses a token whose customer is gone, such as a
// mini-program account merged into a member: the mini-program then logs in
// again and gets the member.
func (s *Service) liveCustomer(tenantID int64, who CustomerIdentity) error {
	if _, err := s.repo.FindCustomer(tenantID, who.CustomerID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.Unauthorized("登录已失效，请重新进入")
		}
		return apperr.Internal(err)
	}
	return nil
}

// session exchanges the login code with WeChat using the tenant's own
// AppID and AppSecret.
func (s *Service) session(tenantID int64, code string) (Session, error) {
	if s.integrations != nil {
		appID, secret, ok, err := s.integrations.Credentials(tenantID, kindWechatMini)
		if err != nil {
			return Session{}, apperr.Internal(err)
		}
		if ok {
			if s.exchanger == nil {
				return Session{}, apperr.Internal(errors.New("wx: session exchanger not configured"))
			}
			sess, err := s.exchanger.Exchange(appID, secret, code)
			if err != nil {
				return Session{}, apperr.Unauthorized("微信登录失败，请重试")
			}
			return sess, nil
		}
	}
	if s.devLogin {
		return Session{OpenID: code}, nil
	}
	return Session{}, apperr.BadRequest("商户未配置小程序，无法登录")
}

// Login signs a mini-program user in: the tenant comes from the AppID, the
// openid from WeChat. A first login creates the customer.
func (s *Service) Login(appID string, req LoginRequest) (*LoginResponse, error) {
	tenantID, err := s.resolveTenant(appID, req.StoreID)
	if err != nil {
		return nil, err
	}
	sess, err := s.session(tenantID, req.Code)
	if err != nil {
		return nil, err
	}
	openID := sess.OpenID
	customer, err := s.repo.FindCustomerByOpenID(tenantID, openID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// customers.tier_id references membership_tiers, so a new customer
		// needs one of the tenant's tiers.
		tierID, err := s.repo.FindEntryTier(tenantID)
		if err != nil {
			return nil, apperr.Internal(fmt.Errorf("tenant %d has no membership tier: %w", tenantID, err))
		}
		customer = &member.Customer{
			TenantID:        tenantID,
			TierID:          tierID,
			Name:            "微信顾客",
			Phone:           wxPhone(openID),
			Source:          2,
			WechatOpenID:    openID,
			WechatUnionID:   sess.UnionID,
			RegisterStoreID: &req.StoreID,
		}
		if err := s.repo.CreateCustomer(customer); err != nil {
			return nil, apperr.Internal(err)
		}
	} else if err != nil {
		return nil, apperr.Internal(err)
	} else if sess.UnionID != "" && customer.WechatUnionID != sess.UnionID {
		// Known from now on: official-account followers are matched by it.
		if err := s.repo.SetUnionID(tenantID, customer.ID, sess.UnionID); err != nil {
			return nil, apperr.Internal(err)
		}
	}

	token, err := s.issueCustomerToken(tenantID, customer.ID)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	return &LoginResponse{
		CustomerID: customer.ID,
		Token:      token,
	}, nil
}

func (s *Service) ListServiceOfferings(appID string, storeID int64) ([]ServiceOffering, error) {
	tenantID, err := s.resolveTenant(appID, storeID)
	if err != nil {
		return nil, err
	}
	offerings, err := s.repo.ListBookableOfferings(tenantID, storeID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return offerings, nil
}

func (s *Service) CreateAppointment(appID string, who CustomerIdentity, req CreateAppointmentRequest) (*appointment.Appointment, error) {
	if s.appointments == nil {
		return nil, apperr.Internal(errors.New("appointment service not configured"))
	}
	tenantID, err := s.customerStoreTenant(appID, who, req.StoreID)
	if err != nil {
		return nil, err
	}
	enabled, err := s.onlineBookingEnabled(tenantID, req.StoreID)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, apperr.BadRequest("线上预约已关闭，请联系门店预约")
	}
	ownerID, err := s.repo.FindPetOwnerID(tenantID, req.PetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("宠物不存在")
		}
		return nil, apperr.Internal(err)
	}
	if ownerID != who.CustomerID {
		return nil, apperr.Forbidden("只能为自己的宠物预约")
	}
	offering, err := s.repo.FindOffering(tenantID, req.ServiceOfferingID, req.StoreID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("服务项目不存在或不可线上预约")
		}
		return nil, apperr.Internal(err)
	}

	if err := s.checkSlot(tenantID, req.StoreID, req.ScheduledStart, offering.DurationMin, s.now()); err != nil {
		return nil, err
	}

	return s.appointments.Create(tenantID, appointment.CreateAppointmentRequest{
		StoreID:        req.StoreID,
		CustomerID:     who.CustomerID,
		PetID:          req.PetID,
		Source:         2,
		ScheduledStart: req.ScheduledStart,
		Items: []appointment.CreateAppointmentItem{{
			ServiceOfferingID: offering.ID,
			ServiceName:       offering.Name,
			Price:             offering.Price,
			DurationMin:       offering.DurationMin,
		}},
	})
}

func (s *Service) CancelAppointment(appID string, who CustomerIdentity, storeID, appointmentID int64, now time.Time) error {
	manager, ok := s.appointments.(appointmentManager)
	if !ok {
		return apperr.Internal(errors.New("appointment cancellation service not configured"))
	}
	tenantID, err := s.customerStoreTenant(appID, who, storeID)
	if err != nil {
		return err
	}
	appt, err := manager.GetByID(tenantID, appointmentID, storeID)
	if err != nil {
		return err
	}
	if appt.CustomerID == nil || *appt.CustomerID != who.CustomerID {
		// Same response as a missing appointment so IDs cannot be probed.
		return apperr.NotFound("预约不存在")
	}
	deadlineHours, err := s.cancelDeadlineHours(tenantID, storeID)
	if err != nil {
		return err
	}
	if appt.ScheduledStart.Sub(now.UTC()) < time.Duration(deadlineHours)*time.Hour {
		return apperr.BadRequest("距预约开始不足" + strconv.Itoa(deadlineHours) + "小时，不能自助取消")
	}
	return manager.Transition(tenantID, appointmentID, storeID, appointment.ActionCancel)
}

func (s *Service) onlineBookingEnabled(tenantID, storeID int64) (bool, error) {
	settings, err := s.storeSettings(tenantID, storeID)
	if err != nil {
		return false, err
	}
	value, ok := settings["feature.online_booking_enabled"].(bool)
	if !ok {
		return true, nil
	}
	return value, nil
}

func (s *Service) cancelDeadlineHours(tenantID, storeID int64) (int, error) {
	settings, err := s.storeSettings(tenantID, storeID)
	if err != nil {
		return 0, err
	}
	value, ok := numericSetting(settings["appointment.cancel_deadline_hours"])
	if !ok || value < 0 {
		return 2, nil
	}
	return int(value), nil
}

func (s *Service) storeSettings(tenantID, storeID int64) (map[string]interface{}, error) {
	if s.settings == nil {
		return map[string]interface{}{}, nil
	}
	settings, err := s.settings.GetAll(tenantID, storeID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return settings, nil
}

func numericSetting(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case float64:
		return v, true
	default:
		return 0, false
	}
}

// wxPhone is the placeholder phone of a customer who signed up in the
// mini-program, until they bind a real one: "wx" and 18 hex digits of the
// openid's SHA-256. (customers.phone is unique per tenant and 20 long; a
// cut-off openid could repeat, a hash in practice does not.)
func wxPhone(openID string) string {
	sum := sha256.Sum256([]byte(openID))
	return "wx" + hex.EncodeToString(sum[:])[:18]
}
