package wx

import "github.com/gin-gonic/gin"

func RegisterRoutes(r *gin.RouterGroup, h *Handler, idem, loginLimit gin.HandlerFunc) {
	wx := r.Group("/wx")
	{
		wx.POST("/auth/login", loginLimit, h.Login)
		wx.GET("/service-offerings", h.ServiceOfferings)
		wx.POST("/appointments", idem, h.CreateAppointment)
		wx.POST("/appointments/:id/cancel", h.CancelAppointment)
		wx.GET("/appointments", h.MyAppointments)
		wx.GET("/stores", h.Stores)
		wx.GET("/available-slots", h.AvailableSlots)
		wx.GET("/pets", h.Pets)
		wx.POST("/pets", idem, h.CreatePet)
		wx.GET("/me", h.Me)
		wx.GET("/wallet-transactions", h.ledger("wallet"))
		wx.GET("/points-transactions", h.ledger("points"))
		wx.GET("/orders", h.Orders)
		wx.POST("/me/phone", idem, h.BindPhone)
		wx.GET("/messages", h.Messages)
		wx.GET("/messages/unread-count", h.UnreadMessages)
		wx.POST("/messages/read", h.ReadMessages)
		wx.GET("/subscribe-templates", h.SubscribeTemplates)
		wx.POST("/subscriptions", h.Subscribe)
	}
}
