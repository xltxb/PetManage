package wx

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// storeLoc is the stores' time zone: business hours and dates are local.
var storeLoc = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

const slotStep = 30 * time.Minute

// WithDefaultTenant names the tenant used, outside production, by
// requests that carry no AppID and no store (the store list).
func WithDefaultTenant(code string) Option {
	return func(s *Service) { s.defaultTenantCode = code }
}

// appTenant finds the tenant of a request that names no store: by AppID,
// or outside production the default tenant.
func (s *Service) appTenant(appID string) (int64, error) {
	if appID != "" {
		if s.integrations == nil {
			return 0, apperr.Internal(errors.New("wx: integrations not configured"))
		}
		tenantID, err := s.integrations.TenantByAppID(kindWechatMini, appID)
		if err != nil {
			return 0, err
		}
		return s.bind(tenantID)
	}
	if !s.devLogin || s.defaultTenantCode == "" {
		return 0, apperr.BadRequest("缺少小程序 AppID（请求头 X-Wx-AppId）")
	}
	tenantID, err := s.repo.FindTenantIDByCode(s.defaultTenantCode)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, apperr.NotFound("小程序未登记")
	}
	if err != nil {
		return 0, apperr.Internal(err)
	}
	return s.bind(tenantID)
}

// customerTenant checks the customer's token belongs to this mini-program's
// tenant, for requests that name no store.
func (s *Service) customerTenant(appID string, who CustomerIdentity) (int64, error) {
	if appID == "" && s.devLogin {
		tenantID, err := s.bind(who.TenantID)
		if err != nil {
			return 0, err
		}
		return tenantID, s.liveCustomer(tenantID, who)
	}
	tenantID, err := s.appTenant(appID)
	if err != nil {
		return 0, err
	}
	if tenantID != who.TenantID {
		return 0, apperr.Unauthorized("无效的小程序登录态")
	}
	return tenantID, s.liveCustomer(tenantID, who)
}

// ListStores lists the merchant's open stores.
func (s *Service) ListStores(appID string) ([]Store, error) {
	tenantID, err := s.appTenant(appID)
	if err != nil {
		return nil, err
	}
	stores, err := s.repo.ListStores(tenantID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return stores, nil
}

// ListPets lists the customer's pets.
func (s *Service) ListPets(appID string, who CustomerIdentity) ([]Pet, error) {
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return nil, err
	}
	pets, err := s.repo.ListPets(tenantID, who.CustomerID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return pets, nil
}

// CreatePet adds a pet to the customer's profile.
func (s *Service) CreatePet(appID string, who CustomerIdentity, req CreatePetRequest) (*Pet, error) {
	tenantID, err := s.customerStoreTenant(appID, who, req.StoreID)
	if err != nil {
		return nil, err
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Breed = strings.TrimSpace(req.Breed)
	switch {
	case req.Name == "" || utf8.RuneCountInString(req.Name) > 32:
		return nil, apperr.BadRequest("请填写宠物名字（最多 32 字）")
	case req.Species != 1 && req.Species != 2 && req.Species != 9:
		return nil, apperr.BadRequest("请选择宠物种类")
	case req.Gender < 0 || req.Gender > 2:
		return nil, apperr.BadRequest("无效的性别")
	case utf8.RuneCountInString(req.Breed) > 32:
		return nil, apperr.BadRequest("品种最多 32 字")
	}
	id, err := s.repo.CreatePet(tenantID, who.CustomerID, req)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &Pet{ID: id, Name: req.Name, Species: req.Species, Breed: req.Breed}, nil
}

// MyAppointments lists the customer's appointments from today on.
func (s *Service) MyAppointments(appID string, who CustomerIdentity, now time.Time) ([]MyAppointment, error) {
	tenantID, err := s.customerTenant(appID, who)
	if err != nil {
		return nil, err
	}
	local := now.In(storeLoc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, storeLoc)
	list, err := s.repo.ListCustomerAppointments(tenantID, who.CustomerID, today)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return list, nil
}

// slotCapacity is how many bookings the store can serve at once: its
// active stations, at least one.
func (s *Service) slotCapacity(tenantID, storeID int64) (int64, error) {
	n, err := s.repo.CountStations(tenantID, storeID)
	if err != nil {
		return 0, apperr.Internal(err)
	}
	if n < 1 {
		n = 1
	}
	return n, nil
}

func (s *Service) businessHours(tenantID, storeID int64) (time.Duration, time.Duration, error) {
	settings, err := s.storeSettings(tenantID, storeID)
	if err != nil {
		return 0, 0, err
	}
	open, close := 9*time.Hour, 21*time.Hour
	if hours, ok := settings["store.business_hours"].(map[string]interface{}); ok {
		if v, ok := hours["open"].(string); ok {
			if d, ok := clock(v); ok {
				open = d
			}
		}
		if v, ok := hours["close"].(string); ok {
			if d, ok := clock(v); ok {
				close = d
			}
		}
	}
	return open, close, nil
}

func clock(hhmm string) (time.Duration, bool) {
	var h, m int
	if _, err := fmt.Sscanf(hhmm, "%d:%d", &h, &m); err != nil || h < 0 || h > 24 || m < 0 || m > 59 {
		return 0, false
	}
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute, true
}

// AvailableSlots lists the start times of one day at which the service fits
// in business hours; a slot is available while fewer bookings overlap it
// than the store has stations, and it is not in the past.
func (s *Service) AvailableSlots(appID string, storeID, offeringID int64, date string, now time.Time) ([]Slot, error) {
	tenantID, err := s.resolveTenant(appID, storeID)
	if err != nil {
		return nil, err
	}
	day, err := time.ParseInLocation("2006-01-02", date, storeLoc)
	if err != nil {
		return nil, apperr.BadRequest("日期格式应为 YYYY-MM-DD")
	}
	offering, err := s.repo.FindOffering(tenantID, offeringID, storeID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.NotFound("服务项目不存在或不可线上预约")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	open, close, err := s.businessHours(tenantID, storeID)
	if err != nil {
		return nil, err
	}
	capacity, err := s.slotCapacity(tenantID, storeID)
	if err != nil {
		return nil, err
	}
	length := time.Duration(offering.DurationMin) * time.Minute
	if length <= 0 {
		length = slotStep
	}
	slots := []Slot{}
	for t := day.Add(open); !t.Add(length).After(day.Add(close)); t = t.Add(slotStep) {
		busy, err := s.repo.CountBusy(tenantID, storeID, t, t.Add(length))
		if err != nil {
			return nil, apperr.Internal(err)
		}
		slots = append(slots, Slot{Start: t, Label: t.Format("15:04"), Available: t.After(now) && busy < capacity})
	}
	return slots, nil
}

// checkSlot refuses a booking in the past, outside business hours or in a
// full slot.
func (s *Service) checkSlot(tenantID, storeID int64, start time.Time, durationMin int, now time.Time) error {
	if !start.After(now) {
		return apperr.BadRequest("预约时间已过，请重新选择")
	}
	open, close, err := s.businessHours(tenantID, storeID)
	if err != nil {
		return err
	}
	length := time.Duration(durationMin) * time.Minute
	if length <= 0 {
		length = slotStep
	}
	local := start.In(storeLoc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, storeLoc)
	if start.Before(day.Add(open)) || start.Add(length).After(day.Add(close)) {
		return apperr.BadRequest("不在门店营业时间内")
	}
	capacity, err := s.slotCapacity(tenantID, storeID)
	if err != nil {
		return err
	}
	busy, err := s.repo.CountBusy(tenantID, storeID, start, start.Add(length))
	if err != nil {
		return apperr.Internal(err)
	}
	if busy >= capacity {
		return apperr.New(errcode.ResourceConflict, "该时段已约满，请选择其他时间")
	}
	return nil
}
