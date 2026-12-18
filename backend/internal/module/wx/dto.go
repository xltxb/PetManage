package wx

import "time"

type LoginRequest struct {
	Code    string `json:"code" binding:"required"`
	StoreID int64  `json:"store_id" binding:"required"`
}

type LoginResponse struct {
	CustomerID int64  `json:"customer_id"`
	Token      string `json:"token"`
}

type ServiceOffering struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Price       int64  `json:"price"`
	DurationMin int    `json:"duration_min"`
}

type CreateAppointmentRequest struct {
	StoreID           int64     `json:"store_id" binding:"required"`
	PetID             int64     `json:"pet_id" binding:"required"`
	ServiceOfferingID int64     `json:"service_offering_id" binding:"required"`
	ScheduledStart    time.Time `json:"scheduled_start" binding:"required"`
}

// Store is a store customers can pick.
type Store struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Phone   string `json:"phone"`
}

// Pet is one of the customer's pets.
type Pet struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Species int16  `json:"species"`
	Breed   string `json:"breed"`
}

// CreatePetRequest is the POST /wx/pets body. Species: 1 dog, 2 cat, 9 other.
type CreatePetRequest struct {
	StoreID int64  `json:"store_id" binding:"required"`
	Name    string `json:"name"`
	Species int16  `json:"species"`
	Breed   string `json:"breed"`
	Gender  int16  `json:"gender"`
}

// Slot is a bookable start time.
type Slot struct {
	Start     time.Time `json:"start"`
	Label     string    `json:"label"`
	Available bool      `json:"available"`
}

// MyAppointment is one of the customer's upcoming appointments.
type MyAppointment struct {
	ID             int64      `json:"id"`
	StoreID        int64      `json:"store_id"`
	StoreName      string     `json:"store_name"`
	Status         string     `json:"status"`
	ScheduledStart time.Time  `json:"scheduled_start"`
	ScheduledEnd   *time.Time `json:"scheduled_end"`
	PetName        string     `json:"pet_name"`
	ServiceName    string     `json:"service_name"`
}
