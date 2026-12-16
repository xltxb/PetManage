package appointment

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
)

// Service handles appointment business logic.
type Service struct {
	repo     Repository
	notifier Notifier
	settings SettingsProvider
}

type Notifier interface {
	Send(notification.SendRequest) error
}

type SettingsProvider interface {
	GetAll(storeID int64) (map[string]interface{}, error)
}

type Option func(*Service)

func WithNotifier(n Notifier) Option {
	return func(s *Service) {
		s.notifier = n
	}
}

func WithSettings(p SettingsProvider) Option {
	return func(s *Service) {
		s.settings = p
	}
}

func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{repo: repo}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Create creates a new appointment with items after validating no resource conflict.
func (s *Service) Create(req CreateAppointmentRequest) (*Appointment, error) {
	if err := s.resolveItems(&req); err != nil {
		return nil, err
	}
	if err := s.checkPetOwner(req); err != nil {
		return nil, err
	}

	// Calculate totals and the end time from items first: the conflict
	// check below needs the real time range.
	totalAmount, durationMin := s.CalculateTotals(req.Items)
	if req.TotalAmount == 0 {
		req.TotalAmount = totalAmount
	}
	if req.ScheduledEnd.IsZero() && durationMin > 0 {
		req.ScheduledEnd = req.ScheduledStart.Add(time.Duration(durationMin) * time.Minute)
	}
	if req.ScheduledStart.IsZero() || !req.ScheduledEnd.After(req.ScheduledStart) {
		return nil, apperr.BadRequest("预约时段无效：结束时间必须晚于开始时间")
	}

	var customerID, petID, stationID, staffUserID, createdBy *int64
	if req.CustomerID > 0 {
		customerID = &req.CustomerID
	}
	if req.PetID > 0 {
		petID = &req.PetID
	}
	if req.StationID > 0 {
		stationID = &req.StationID
	}
	if req.StaffUserID > 0 {
		staffUserID = &req.StaffUserID
	}
	if req.CreatedBy > 0 {
		createdBy = &req.CreatedBy
	}

	source := req.Source
	if source == 0 {
		source = 1 // default: backend
	}

	a := &Appointment{
		StoreID:        req.StoreID,
		CustomerID:     customerID,
		PetID:          petID,
		Source:         source,
		Status:         StatusPending,
		ScheduledStart: req.ScheduledStart,
		ScheduledEnd:   req.ScheduledEnd,
		StationID:      stationID,
		StaffUserID:    staffUserID,
		ContactName:    req.ContactName,
		ContactPhone:   req.ContactPhone,
		TotalAmount:    req.TotalAmount,
		Remark:         req.Remark,
		CreatedBy:      createdBy,
	}

	// The conflict check, the appointment and its items commit together, so a
	// failed item insert cannot leave an item-less appointment holding a station.
	err := s.repo.WithTx(func(r Repository) error {
		if req.StationID > 0 {
			if err := r.LockStation(req.StoreID, req.StationID); err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return apperr.NotFound("工位不存在")
				}
				return apperr.Internal(err)
			}
			conflict, err := r.CheckResourceConflict(req.StoreID, req.StationID, req.ScheduledStart, req.ScheduledEnd, 0)
			if err != nil {
				return apperr.Internal(err)
			}
			if conflict {
				return apperr.New(errcode.ResourceConflict, "该工位在所选时段已被占用")
			}
		}
		if err := r.Create(a); err != nil {
			return apperr.Internal(err)
		}

		// Create appointment items
		items := make([]AppointmentItem, len(req.Items))
		for i, item := range req.Items {
			var itemStationID *int64
			if item.StationID > 0 {
				sid := item.StationID
				itemStationID = &sid
			}
			items[i] = AppointmentItem{
				AppointmentID:     a.ID,
				ServiceOfferingID: item.ServiceOfferingID,
				ServiceName:       item.ServiceName,
				Price:             item.Price,
				DurationMin:       item.DurationMin,
				StationID:         itemStationID,
			}
		}
		if err := r.CreateItems(items); err != nil {
			return apperr.Internal(err)
		}
		return nil
	})
	if err != nil {
		var ae *apperr.AppError
		if errors.As(err, &ae) {
			return nil, ae
		}
		return nil, apperr.Internal(err)
	}

	if s.notifier != nil && a.CustomerID != nil {
		_ = s.notifier.Send(notification.SendRequest{
			StoreID:      a.StoreID,
			CustomerID:   *a.CustomerID,
			TemplateCode: "appointment_confirmed",
			Channel:      notification.ChannelInApp,
			Payload: map[string]string{
				"appointment_id": strconv.FormatInt(a.ID, 10),
				"start_at":       a.ScheduledStart.Format(time.RFC3339),
			},
		})
	}

	return a, nil
}

// resolveItems fills each item that names a service offering with the
// store's own name, price and duration, so a client cannot set its own price.
// Clearing TotalAmount makes Create recompute it from the resolved items.
func (s *Service) resolveItems(req *CreateAppointmentRequest) error {
	resolved := false
	for i := range req.Items {
		item := &req.Items[i]
		if item.ServiceOfferingID <= 0 {
			continue
		}
		offering, err := s.repo.FindServiceOffering(item.ServiceOfferingID, req.StoreID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperr.BadRequest("服务项目不存在或已下架")
			}
			return apperr.Internal(err)
		}
		item.ServiceName = offering.Name
		item.Price = offering.Price
		item.DurationMin = offering.DurationMin
		resolved = true
	}
	if resolved {
		req.TotalAmount = 0
	}
	return nil
}

// checkPetOwner rejects a pet that does not belong to the given customer.
func (s *Service) checkPetOwner(req CreateAppointmentRequest) error {
	if req.PetID <= 0 || req.CustomerID <= 0 {
		return nil
	}
	owner, err := s.repo.FindPetOwnerID(req.PetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.BadRequest("宠物不存在")
		}
		return apperr.Internal(err)
	}
	if owner != req.CustomerID {
		return apperr.BadRequest("该宠物不属于所选会员")
	}
	return nil
}

// ListServiceOfferings returns the services the store can book.
func (s *Service) ListServiceOfferings(storeID int64) ([]ServiceOffering, error) {
	list, err := s.repo.ListServiceOfferings(storeID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return list, nil
}

// ListStations returns the store's bookable stations.
func (s *Service) ListStations(storeID int64) ([]Station, error) {
	list, err := s.repo.ListStations(storeID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return list, nil
}

// Transition performs a state machine transition on an appointment.
func (s *Service) Transition(id, storeID int64, action string) error {
	a, err := s.repo.FindByIDWithStore(id, storeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("预约不存在")
		}
		return apperr.Internal(err)
	}

	if !IsValidTransition(a.Status, action) {
		return apperr.New(errcode.StateTransitionInvalid,
			"预约状态不可从 "+statusLabel(a.Status)+" 变更为 "+actionLabel(action))
	}

	a.Status = targetStatus(action)
	if action == ActionCancel {
		a.CancelledReason = "" // set by handler if provided
	}

	if err := s.repo.Update(a); err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// GetByID returns an appointment by ID with store validation.
func (s *Service) GetByID(id, storeID int64) (*Appointment, error) {
	a, err := s.repo.FindByIDWithStore(id, storeID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("预约不存在")
		}
		return nil, apperr.Internal(err)
	}
	return a, nil
}

// GetView returns an appointment with its pet, customer and items.
func (s *Service) GetView(id, storeID int64) (*AppointmentView, error) {
	a, err := s.GetByID(id, storeID)
	if err != nil {
		return nil, err
	}
	views, err := s.describe([]Appointment{*a})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// List returns a paginated list of appointments for a store.
func (s *Service) List(storeID int64, status string, start, end time.Time, page, pageSize int) ([]AppointmentView, int64, error) {
	list, total, err := s.repo.ListByStore(storeID, status, start, end, page, pageSize)
	if err != nil {
		return nil, 0, apperr.Internal(err)
	}
	views, err := s.describe(list)
	if err != nil {
		return nil, 0, err
	}
	return views, total, nil
}

// describe adds pet, customer and items to appointments, with one query per
// kind of record rather than per appointment.
func (s *Service) describe(list []Appointment) ([]AppointmentView, error) {
	ids := make([]int64, 0, len(list))
	var petIDs, customerIDs []int64
	for _, a := range list {
		ids = append(ids, a.ID)
		if a.PetID != nil {
			petIDs = append(petIDs, *a.PetID)
		}
		if a.CustomerID != nil {
			customerIDs = append(customerIDs, *a.CustomerID)
		}
	}

	items, err := s.repo.FindItemsFor(ids)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	petNames, err := s.repo.PetNames(petIDs)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	customerNames, err := s.repo.CustomerNames(customerIDs)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	itemsByAppt := make(map[int64][]AppointmentItem, len(list))
	for _, item := range items {
		itemsByAppt[item.AppointmentID] = append(itemsByAppt[item.AppointmentID], item)
	}
	views := make([]AppointmentView, len(list))
	for i, a := range list {
		views[i] = AppointmentView{Appointment: a, Items: itemsByAppt[a.ID]}
		if views[i].Items == nil {
			views[i].Items = []AppointmentItem{}
		}
		if a.PetID != nil {
			if name, ok := petNames[*a.PetID]; ok {
				views[i].Pet = &NamedRef{ID: *a.PetID, Name: name}
			}
		}
		if a.CustomerID != nil {
			if name, ok := customerNames[*a.CustomerID]; ok {
				views[i].Customer = &NamedRef{ID: *a.CustomerID, Name: name}
			}
		}
	}
	return views, nil
}

func (s *Service) GetWeekSchedule(storeID, stationID int64, weekStart time.Time) (*WeekScheduleResponse, error) {
	start := dateStartUTC(weekStart)
	end := start.AddDate(0, 0, 7)
	list, _, err := s.repo.ListByStore(storeID, "", start, end, 1, 500)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	days := make([]WeekScheduleDay, 7)
	dayIndex := make(map[string]int, 7)
	for i := 0; i < 7; i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		days[i] = WeekScheduleDay{Date: date, Appointments: []WeekScheduleAppointment{}}
		dayIndex[date] = i
	}

	for _, a := range list {
		if a.StationID == nil || *a.StationID != stationID {
			continue
		}
		date := a.ScheduledStart.UTC().Format("2006-01-02")
		idx, ok := dayIndex[date]
		if !ok {
			continue
		}
		days[idx].Appointments = append(days[idx].Appointments, WeekScheduleAppointment{
			ID:             a.ID,
			Status:         a.Status,
			ScheduledStart: a.ScheduledStart,
			ScheduledEnd:   a.ScheduledEnd,
			CustomerID:     a.CustomerID,
			PetID:          a.PetID,
			ContactName:    a.ContactName,
			TotalAmount:    a.TotalAmount,
		})
	}

	return &WeekScheduleResponse{
		StationID: stationID,
		WeekStart: start.Format("2006-01-02"),
		WeekEnd:   end.Format("2006-01-02"),
		Days:      days,
	}, nil
}

// CalculateTotals computes total amount and duration from appointment items.
func (s *Service) CalculateTotals(items []CreateAppointmentItem) (amount int64, durationMin int) {
	for _, item := range items {
		amount += item.Price
		durationMin += item.DurationMin
	}
	return
}

// GetAvailableSlots returns available 30-minute time slots for a station on a date.
func (s *Service) GetAvailableSlots(storeID, stationID int64, date time.Time) ([]string, error) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	openHour, openMinute, closeHour, closeMinute, err := s.businessHours(storeID)
	if err != nil {
		return nil, err
	}
	openTime := time.Date(date.Year(), date.Month(), date.Day(), openHour, openMinute, 0, 0, loc)
	closeTime := time.Date(date.Year(), date.Month(), date.Day(), closeHour, closeMinute, 0, 0, loc)

	// Bookings that still hold this station during business hours. Uses the
	// same status rules as CheckResourceConflict, so a slot shown as free can
	// really be booked.
	existing, err := s.repo.ListStationBookings(storeID, stationID, openTime, closeTime)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	var blocked []timeBlock
	for _, a := range existing {
		blocked = append(blocked, timeBlock{a.ScheduledStart, a.ScheduledEnd})
	}

	// Generate 30-min slots
	var slots []string
	for t := openTime; t.Before(closeTime); t = t.Add(30 * time.Minute) {
		slotEnd := t.Add(30 * time.Minute)
		if slotEnd.After(closeTime) {
			break
		}
		if !isBlocked(t, slotEnd, blocked) {
			slots = append(slots, t.Format("15:04")+"-"+slotEnd.Format("15:04"))
		}
	}
	return slots, nil
}

func (s *Service) businessHours(storeID int64) (int, int, int, int, error) {
	if s.settings == nil {
		return 9, 0, 21, 0, nil
	}

	settings, err := s.settings.GetAll(storeID)
	if err != nil {
		return 0, 0, 0, 0, apperr.Internal(err)
	}
	hours, ok := settings["store.business_hours"].(map[string]interface{})
	if !ok {
		return 9, 0, 21, 0, nil
	}
	open, ok := hours["open"].(string)
	if !ok {
		return 9, 0, 21, 0, nil
	}
	closeAt, ok := hours["close"].(string)
	if !ok {
		return 9, 0, 21, 0, nil
	}

	openHour, openMinute, err := parseHourMinute(open)
	if err != nil {
		return 0, 0, 0, 0, apperr.BadRequest("营业开始时间配置无效")
	}
	closeHour, closeMinute, err := parseHourMinute(closeAt)
	if err != nil {
		return 0, 0, 0, 0, apperr.BadRequest("营业结束时间配置无效")
	}
	return openHour, openMinute, closeHour, closeMinute, nil
}

func parseHourMinute(value string) (int, int, error) {
	parts := strings.Split(value, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid time of day %q", value)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, err
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("invalid time of day %q", value)
	}
	return hour, minute, nil
}

type timeBlock struct{ start, end time.Time }

func dateStartUTC(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func isBlocked(start, end time.Time, blocked []timeBlock) bool {
	for _, b := range blocked {
		if start.Before(b.end) && end.After(b.start) {
			return true
		}
	}
	return false
}

func statusLabel(s string) string {
	switch s {
	case StatusPending:
		return "待到店"
	case StatusArrived:
		return "已到店"
	case StatusInProgress:
		return "进行中"
	case StatusCompleted:
		return "已完成"
	case StatusCancelled:
		return "已取消"
	case StatusNoShow:
		return "未到店"
	default:
		return s
	}
}

func actionLabel(a string) string {
	switch a {
	case ActionArrive:
		return "到店"
	case ActionStart:
		return "开始"
	case ActionComplete:
		return "完成"
	case ActionCancel:
		return "取消"
	case ActionNoShow:
		return "标记未到"
	default:
		return a
	}
}
