package settlement

// CreateSettlementRequest is the POST /settlements body.
type CreateSettlementRequest struct {
	StoreID    int64                  `json:"store_id"`
	CustomerID int64                  `json:"customer_id"`
	BizType    string                 `json:"biz_type" binding:"required"`
	Items      []SettlementItemRequest `json:"items" binding:"required,min=1,dive"`
	Remark     string                 `json:"remark"`
}

// SettlementItemRequest is an item in the settlement request.
type SettlementItemRequest struct {
	SourceType string `json:"source_type" binding:"required,oneof=appointment boarding_order product recharge"`
	SourceID   int64  `json:"source_id"`
	Name       string `json:"name" binding:"required"`
	UnitPrice  int64  `json:"unit_price" binding:"gte=0"`
	Quantity   int    `json:"quantity" binding:"gte=0"`
}

// PayRequest is the POST /settlements/:id/pay body.
type PayRequest struct {
	Method     string `json:"method" binding:"required,oneof=cash wallet pos wechat alipay"`
	Amount     int64  `json:"amount" binding:"gte=0"`
	OperatorID int64  `json:"-"` // set from the JWT, never from the body
}

// RefundRequest is the POST /settlements/:id/refund body.
type RefundRequest struct {
	OperatorID int64  `json:"-"` // set from the JWT, never from the body
	Reason     string `json:"reason" binding:"required"`
}
