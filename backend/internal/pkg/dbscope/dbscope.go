// Package dbscope binds each request to one database connection that
// carries the request's tenant, for PostgreSQL row-level security
// (migration 000006).
//
// The RLS policies read two settings of the connection:
//
//	app.tenant_id   the tenant whose rows are visible and writable
//	app.rls_bypass  'on' for the few cross-tenant jobs; otherwise unset
//
// With neither set a connection sees no rows of the protected tables, so a
// query that forgets the tenant fails closed. Every scope sets both settings
// when it starts and clears them when it ends; since each scope starts by
// setting them, a value left behind by an interrupted request can never
// leak into the next one.
package dbscope

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

const ctxKey = "dbscope.conn"

func apply(conn *gorm.DB, tenantID int64, bypass bool) error {
	tenant, flag := "", ""
	if tenantID > 0 {
		tenant = strconv.FormatInt(tenantID, 10)
	}
	if bypass {
		flag = "on"
	}
	return conn.Exec("SELECT set_config('app.tenant_id', ?, false), set_config('app.rls_bypass', ?, false)", tenant, flag).Error
}

// session makes the held connection safe to share: gorm's Connection hands
// back a handle whose query conditions accumulate across calls, while a
// Session starts every query afresh on the same connection.
func session(held *gorm.DB) *gorm.DB {
	return held.Session(&gorm.Session{})
}

// run holds one connection for the rest of the request.
func run(db *gorm.DB, c *gin.Context, tenantID int64) {
	err := db.Connection(func(held *gorm.DB) error {
		conn := session(held)
		if err := apply(conn, tenantID, false); err != nil {
			return err
		}
		defer apply(conn, 0, false) //nolint:errcheck // the next scope sets both again
		c.Set(ctxKey, conn)
		c.Next()
		return nil
	})
	if err != nil && !c.Writer.Written() {
		response.Error(c, apperr.Internal(err))
		c.Abort()
	}
}

// Tenant binds the request to a connection limited to the authenticated
// user's tenant. It runs after the auth and tenant middleware.
func Tenant(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID := authctx.TenantID(c)
		if tenantID <= 0 {
			response.Error(c, apperr.Unauthorized())
			c.Abort()
			return
		}
		run(db, c, tenantID)
	}
}

// Unbound binds the request to a connection with no tenant yet, for
// requests that learn their tenant later (the mini-program, from its AppID).
// Until SetTenant is called it sees none of the protected rows.
func Unbound(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) { run(db, c, 0) }
}

// From returns the request's connection, or nil outside a scope.
func From(c *gin.Context) *gorm.DB {
	v, ok := c.Get(ctxKey)
	if !ok {
		return nil
	}
	conn, _ := v.(*gorm.DB)
	return conn
}

// SetTenant limits an Unbound request's connection to a tenant.
func SetTenant(conn *gorm.DB, tenantID int64) error {
	if tenantID <= 0 {
		return errors.New("dbscope: tenant id required")
	}
	return apply(conn, tenantID, false)
}

// Bypass runs fn on a connection that sees every tenant's rows. Only for
// jobs that must work across tenants and keep each row's own tenant (such
// as the vaccine reminder scan); never for request handling.
func Bypass(db *gorm.DB, fn func(conn *gorm.DB) error) error {
	return db.Connection(func(held *gorm.DB) error {
		conn := session(held)
		if err := apply(conn, 0, true); err != nil {
			return err
		}
		defer apply(conn, 0, false) //nolint:errcheck
		return fn(conn)
	})
}

// RoleBypassesRLS reports whether the connected role ignores row-level
// security (a superuser or a role with BYPASSRLS). The server warns at start
// when it does: tenant isolation then rests on the application alone.
func RoleBypassesRLS(db *gorm.DB) (bool, error) {
	var bypass bool
	err := db.Raw(`SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&bypass).Error
	return bypass, err
}
