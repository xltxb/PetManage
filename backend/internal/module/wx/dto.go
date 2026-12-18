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

// Tier is a membership tier as the customer sees it.
type Tier struct {
	Name          string `json:"name"`
	DiscountRate  int16  `json:"discount_rate"`
	MinTotalSpend int64  `json:"min_total_spend"`
}

// Me is the customer's membership card.
type Me struct {
	Name          string `json:"name"`
	Phone         string `json:"phone"` // masked; empty until a real phone is on file
	Tier          *Tier  `json:"tier"`
	NextTier      *Tier  `json:"next_tier"` // nil at the top tier
	WalletBalance int64  `json:"wallet_balance"`
	PointsBalance int64  `json:"points_balance"`
	TotalSpend    int64  `json:"total_spend"`
}

// LedgerEntry is one change of stored value or points.
type LedgerEntry struct {
	ID           int64     `json:"id"`
	Type         string    `json:"type"`
	Amount       int64     `json:"amount"`
	BalanceAfter int64     `json:"balance_after"`
	StoreName    string    `json:"store_name"`
	CreatedAt    time.Time `json:"created_at"`
}

// OrderItem is one line of a settlement.
type OrderItem struct {
	SettlementID int64  `json:"-"`
	Name         string `json:"name"`
	Quantity     int    `json:"quantity"`
	Amount       int64  `json:"amount"`
}

// Order is a paid or refunded settlement of the customer.
type Order struct {
	ID             int64       `json:"id"`
	Code           string      `json:"code"`
	BizType        string      `json:"biz_type"`
	Status         string      `json:"status"`
	StoreName      string      `json:"store_name"`
	TotalAmount    int64       `json:"total_amount"`
	DiscountAmount int64       `json:"discount_amount"`
	PaidAmount     int64       `json:"paid_amount"`
	PaidAt         *time.Time  `json:"paid_at"`
	Methods        string      `json:"methods"` // successful payment methods, comma separated
	Items          []OrderItem `json:"items" gorm:"-"`
}

// BindPhoneRequest carries the code of a getPhoneNumber button.
type BindPhoneRequest struct {
	StoreID int64  `json:"store_id" binding:"required"`
	Code    string `json:"code" binding:"required"`
}

// BindPhoneResponse is the customer after binding. When the phone belonged
// to a member registered in store, the mini-program account was merged
// into that member: CustomerID and Token are then the member's.
type BindPhoneResponse struct {
	CustomerID int64  `json:"customer_id"`
	Token      string `json:"token"`
	Merged     bool   `json:"merged"`
	Phone      string `json:"phone"` // masked
}

// Message is a notification as the customer reads it in the mini-program.
type Message struct {
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	StoreName string    `json:"store_name"`
	CreatedAt time.Time `json:"created_at"`
	Read      bool      `json:"read"`
	// Link is the mini-program page the message leads to, or "".
	Link string `json:"link"`
}

// messageRow is a notification log with its template and, for appointment
// notifications, the appointment's current details.
type messageRow struct {
	ID             int64
	TemplateCode   string
	Payload        string
	CreatedAt      time.Time
	ReadAt         *time.Time
	Title          string
	Content        string
	AppointmentID  *int64
	ScheduledStart *time.Time
	StoreName      string
	PetName        string
	ServiceName    string
}

// SubscribeRequest lists the template IDs wx.requestSubscribeMessage
// answered "accept" for.
type SubscribeRequest struct {
	StoreID  int64    `json:"store_id" binding:"required"`
	Accepted []string `json:"accepted"`
}
