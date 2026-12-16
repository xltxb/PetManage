package member

// WalletRechargeRequest for POST /customers/:id/wallet.
type WalletRechargeRequest struct {
	Amount     int64  `json:"amount" binding:"required,gt=0"`
	StoreID    int64  `json:"-"` // always the request's store scope
	OperatorID int64  `json:"-"` // set from the JWT, never from the body
	Remark     string `json:"remark"`
}

// WalletAdjustRequest for PUT /customers/:id/wallet.
type WalletAdjustRequest struct {
	Amount     int64  `json:"amount" binding:"required"`
	OperatorID int64  `json:"-"` // set from the JWT, never from the body
	Remark     string `json:"remark" binding:"required"`
}
