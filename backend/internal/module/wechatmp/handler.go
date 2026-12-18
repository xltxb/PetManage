package wechatmp

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/dbscope"
)

// Tenants finds a tenant by code.
type Tenants interface {
	TenantByCode(code string) (int64, error)
}

// RegisterRoutes serves the official account's server callback at
// /wechat-mp/{tenant_code}/events (set as the account's 服务器地址(URL), in
// plaintext or compatible mode). The group must be dbscope.Unbound: the
// tenant comes from the URL.
func RegisterRoutes(r *gin.RouterGroup, tenants Tenants, apps Apps, client Client) {
	tenantFor := func(c *gin.Context) (int64, bool) {
		tenantID, err := tenants.TenantByCode(c.Param("tenant"))
		if err != nil || tenantID <= 0 {
			c.String(http.StatusNotFound, "unknown tenant")
			return 0, false
		}
		extra, err := apps.Extra(tenantID, kindWechatMp)
		if err != nil {
			c.String(http.StatusInternalServerError, "error")
			return 0, false
		}
		if !ValidSignature(extra[TokenKey], c.Query("signature"), c.Query("timestamp"), c.Query("nonce")) {
			c.String(http.StatusForbidden, "bad signature")
			return 0, false
		}
		return tenantID, true
	}

	// WeChat checks the URL by asking it to echo echostr.
	r.GET("/wechat-mp/:tenant/events", func(c *gin.Context) {
		if _, ok := tenantFor(c); ok {
			c.String(http.StatusOK, c.Query("echostr"))
		}
	})

	r.POST("/wechat-mp/:tenant/events", func(c *gin.Context) {
		tenantID, ok := tenantFor(c)
		if !ok {
			return
		}
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
		if err != nil {
			c.String(http.StatusBadRequest, "bad body")
			return
		}
		e, err := ParseEvent(body)
		switch {
		case err != nil:
			slog.Warn("wechat-mp: unreadable callback", "tenant", tenantID, "error", err)
		case e.Encrypt != "" && e.MsgType == "":
			slog.Warn("wechat-mp: encrypted (safe mode) callback ignored; use plaintext or compatible mode", "tenant", tenantID)
		default:
			conn := dbscope.From(c)
			if err := dbscope.SetTenant(conn, tenantID); err != nil {
				c.String(http.StatusInternalServerError, "error")
				return
			}
			if err := HandleEvent(NewRepo(conn), apps, client, tenantID, e); err != nil {
				slog.Error("wechat-mp: event not recorded", "tenant", tenantID, "error", err)
				// A non-success answer makes WeChat retry.
				c.String(http.StatusInternalServerError, "error")
				return
			}
		}
		// WeChat expects "success" (or an empty body) when no reply is sent.
		c.String(http.StatusOK, "success")
	})
}
