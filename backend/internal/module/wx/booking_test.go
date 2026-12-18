package wx

import (
	"testing"
	"time"

	"pawprint/backend/internal/pkg/errcode"
)

// day is 2031-06-03 in Shanghai; at returns a time of that day.
func at(hhmm string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02 15:04", "2031-06-03 "+hhmm, storeLoc)
	return t
}

var beforeDay = at("00:00").Add(-time.Hour)

func TestAvailableSlotsFollowHoursCapacityAndClock(t *testing.T) {
	repo := newFakeRepo() // offering 8 lasts 90 minutes
	repo.stations = 2
	repo.busy = [][2]time.Time{{at("10:00"), at("11:00")}, {at("10:30"), at("11:30")}} // 10:30-11:00 is full
	svc := newDevService(repo, nil, WithSettings(fakeSettingsProvider{settings: map[string]interface{}{
		"store.business_hours": map[string]interface{}{"open": "09:00", "close": "18:00"},
	}}))

	slots, err := svc.AvailableSlots("", 1, 8, "2031-06-03", beforeDay)
	if err != nil {
		t.Fatal(err)
	}
	if first, last := slots[0].Label, slots[len(slots)-1].Label; first != "09:00" || last != "16:30" {
		t.Fatalf("slots %s..%s, want 09:00..16:30 (a 90-minute service ends by 18:00)", first, last)
	}
	free := map[string]bool{}
	for _, s := range slots {
		free[s.Label] = s.Available
	}
	// 09:00-10:30 overlaps one booking: still a free station.
	if !free["09:00"] || free["09:30"] || free["10:00"] || free["10:30"] || !free["11:30"] {
		t.Fatalf("availability = %v", free)
	}

	// Later the same day the past slots close.
	slots, _ = svc.AvailableSlots("", 1, 8, "2031-06-03", at("12:10"))
	for _, s := range slots {
		if s.Available && s.Start.Before(at("12:10")) {
			t.Fatalf("past slot %s offered", s.Label)
		}
	}

	if _, err := svc.AvailableSlots("", 1, 8, "03/06/2031", beforeDay); errCode(err) != errcode.BadRequest {
		t.Fatalf("bad date: %v", err)
	}
	if _, err := svc.AvailableSlots("", 1, 77, "2031-06-03", beforeDay); errCode(err) != errcode.NotFound {
		t.Fatalf("unknown offering: %v", err)
	}
	if _, err := svc.AvailableSlots("", 404, 8, "2031-06-03", beforeDay); errCode(err) != errcode.NotFound {
		t.Fatalf("unknown store: %v", err)
	}
}

func TestBookingChecksTheSlot(t *testing.T) {
	repo := newFakeRepo()
	repo.stations = 1
	repo.busy = [][2]time.Time{{at("14:00"), at("15:00")}}
	appt := &fakeAppointmentCreator{}
	svc := newDevService(repo, appt)
	svc.now = func() time.Time { return beforeDay }
	book := func(start time.Time) error {
		_, err := svc.CreateAppointment("", me, CreateAppointmentRequest{StoreID: 1, PetID: 2, ServiceOfferingID: 8, ScheduledStart: start})
		return err
	}
	if err := book(at("14:30")); errCode(err) != errcode.ResourceConflict {
		t.Fatalf("full slot: %v", err)
	}
	if err := book(at("20:00")); errCode(err) != errcode.BadRequest { // 90 min past 21:00
		t.Fatalf("after closing: %v", err)
	}
	if err := book(at("08:30")); errCode(err) != errcode.BadRequest {
		t.Fatalf("before opening: %v", err)
	}
	svc.now = func() time.Time { return at("12:00") }
	if err := book(at("11:00")); errCode(err) != errcode.BadRequest {
		t.Fatalf("in the past: %v", err)
	}
	if appt.req.StoreID != 0 {
		t.Fatal("a refused booking was created")
	}
	if err := book(at("15:00")); err != nil {
		t.Fatalf("free slot: %v", err)
	}
}

func TestStoresPetsAndMyAppointments(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo, nil, WithIntegrations(fakeIntegrations{}), WithDefaultTenant("default"))

	// Production: the AppID names the tenant.
	stores, err := svc.ListStores("wxA")
	if err != nil || len(stores) != 1 || stores[0].ID != 1 {
		t.Fatalf("stores of wxA: %+v %v", stores, err)
	}
	if _, err := svc.ListStores(""); errCode(err) != errcode.BadRequest {
		t.Fatalf("no AppID in production: %v", err)
	}
	// Development: the default tenant.
	dev := newDevService(repo, nil, WithDefaultTenant("default"))
	if stores, err := dev.ListStores(""); err != nil || len(stores) != 1 {
		t.Fatalf("dev stores: %+v %v", stores, err)
	}

	// Another tenant's mini-program cannot use this customer's token.
	if _, err := svc.ListPets("wxB", me); errCode(err) != errcode.Unauthenticated {
		t.Fatalf("token of tenant 1 with tenant 2's AppID: %v", err)
	}
	pets, err := svc.ListPets("wxA", me)
	if err != nil || len(pets) != 1 || pets[0].ID != 2 {
		t.Fatalf("pets: %+v %v", pets, err)
	}

	for name, req := range map[string]CreatePetRequest{
		"no name":     {StoreID: 1, Species: 1},
		"bad species": {StoreID: 1, Name: "x", Species: 5},
		"bad gender":  {StoreID: 1, Name: "x", Species: 1, Gender: 3},
	} {
		if _, err := dev.CreatePet("", me, req); errCode(err) != errcode.BadRequest {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := dev.CreatePet("", me, CreatePetRequest{StoreID: 2, Name: "x", Species: 1}); errCode(err) != errcode.NotFound {
		t.Fatalf("pet at another tenant's store: %v", err)
	}
	pet, err := dev.CreatePet("", me, CreatePetRequest{StoreID: 1, Name: " 豆豆 ", Species: 2})
	if err != nil || pet.Name != "豆豆" || repo.petOwners[pet.ID] != me.CustomerID {
		t.Fatalf("create pet: %+v %v", pet, err)
	}

	if _, err := dev.MyAppointments("", me, at("15:00")); err != nil {
		t.Fatal(err)
	}
	if !repo.listedFrom.Equal(at("00:00")) {
		t.Fatalf("appointments listed from %v, want the start of the store's day", repo.listedFrom)
	}
}
