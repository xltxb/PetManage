package wx

import (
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
}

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
	s := &Service{repo: repo, appointments: appointments}
	for _, opt := range opts {
		opt(s)
	}
	return s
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

// customerStoreTenant checks that the store belongs to the customer's tenant.
func (s *Service) customerStoreTenant(who CustomerIdentity, storeID int64) (int64, error) {
	tenantID, err := s.storeTenant(storeID)
	if err != nil {
		return 0, err
	}
	if tenantID != who.TenantID {
		return 0, errStoreNotFound()
	}
	return tenantID, nil
}

func (s *Service) MockLogin(req LoginRequest) (*LoginResponse, error) {
	tenantID, err := s.storeTenant(req.StoreID)
	if err != nil {
		return nil, err
	}
	customer, err := s.repo.FindCustomerByOpenID(tenantID, req.Code)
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
			Phone:           wxPhone(req.Code),
			Source:          2,
			WechatOpenID:    req.Code,
			RegisterStoreID: &req.StoreID,
		}
		if err := s.repo.CreateCustomer(customer); err != nil {
			return nil, apperr.Internal(err)
		}
	} else if err != nil {
		return nil, apperr.Internal(err)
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

func (s *Service) ListServiceOfferings(storeID int64) ([]ServiceOffering, error) {
	tenantID, err := s.storeTenant(storeID)
	if err != nil {
		return nil, err
	}
	offerings, err := s.repo.ListBookableOfferings(tenantID, storeID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return offerings, nil
}

func (s *Service) CreateAppointment(who CustomerIdentity, req CreateAppointmentRequest) (*appointment.Appointment, error) {
	if s.appointments == nil {
		return nil, apperr.Internal(errors.New("appointment service not configured"))
	}
	tenantID, err := s.customerStoreTenant(who, req.StoreID)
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

func (s *Service) CancelAppointment(who CustomerIdentity, storeID, appointmentID int64, now time.Time) error {
	manager, ok := s.appointments.(appointmentManager)
	if !ok {
		return apperr.Internal(errors.New("appointment cancellation service not configured"))
	}
	tenantID, err := s.customerStoreTenant(who, storeID)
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

func wxPhone(code string) string {
	phone := "wx" + code
	if len(phone) > 20 {
		return phone[:20]
	}
	return phone
}
