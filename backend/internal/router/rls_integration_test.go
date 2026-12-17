package router

import (
	"strconv"
	"testing"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/dbscope"
)

// TestIntegrationRowLevelSecurity checks the database itself (migration
// 000006), independent of the application's own tenant filters.
func TestIntegrationRowLevelSecurity(t *testing.T) {
	e := newTestEnv(t)
	bypass, err := dbscope.RoleBypassesRLS(e.appDB)
	if err != nil {
		t.Fatal(err)
	}
	if bypass {
		t.Fatal("PAWPRINT_TEST_DSN connects as a superuser or BYPASSRLS role, so row-level security is not " +
			"tested; use an ordinary role (backend/deploy/app_role.sql)")
	}
	customer := e.newCustomer(t, 0) // in tenant 1
	_, otherStore := newAttacker(t, e)
	other := e.scalar(t, `SELECT tenant_id FROM stores WHERE id = ?`, otherStore)

	count := func(conn *gorm.DB, q string) int64 {
		var n int64
		if err := conn.Raw(q).Scan(&n).Error; err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	insert := func(conn *gorm.DB, tenant int64) error {
		return conn.Exec(`INSERT INTO pets (tenant_id, customer_id, name) VALUES (?, ?, 'RLS测试')`, tenant, customer).Error
	}

	err = e.appDB.Connection(func(held *gorm.DB) error {
		conn := held.Session(&gorm.Session{})
		// No tenant set: nothing visible, nothing writable.
		if n := count(conn, `SELECT count(*) FROM customers`); n != 0 {
			t.Errorf("without a tenant the app role sees %d customers, want 0", n)
		}
		if err := insert(conn, 1); err == nil {
			t.Error("without a tenant the app role could insert a pet")
		}

		// Tenant 1: exactly its own rows, even with no WHERE at all.
		if err := dbscope.SetTenant(conn, 1); err != nil {
			t.Fatal(err)
		}
		mine := e.scalar(t, `SELECT count(*) FROM customers WHERE tenant_id = 1`)
		if n := count(conn, `SELECT count(*) FROM customers`); n != mine {
			t.Errorf("tenant 1 sees %d customers, want its own %d", n, mine)
		}
		if n := count(conn, `SELECT count(*) FROM customers WHERE tenant_id <> 1`); n != 0 {
			t.Errorf("tenant 1 sees %d customers of other tenants", n)
		}
		if n := count(conn, `SELECT count(*) FROM notification_templates WHERE tenant_id IS NULL`); n == 0 {
			t.Error("tenant 1 cannot read the platform's default templates")
		}
		if err := insert(conn, other); err == nil {
			t.Error("tenant 1 could insert a row for another tenant")
		}
		if err := conn.Exec(`UPDATE customers SET note = 'x' WHERE tenant_id <> 1`).Error; err != nil {
			t.Fatal(err)
		}
		if n := e.scalar(t, `SELECT count(*) FROM customers WHERE tenant_id <> 1 AND note = 'x'`); n != 0 {
			t.Errorf("tenant 1 updated %d rows of other tenants", n)
		}
		if err := insert(conn, 1); err != nil {
			t.Errorf("tenant 1 cannot insert its own row: %v", err)
		}

		// The other tenant: none of tenant 1's rows.
		if err := dbscope.SetTenant(conn, other); err != nil {
			t.Fatal(err)
		}
		if n := count(conn, `SELECT count(*) FROM customers WHERE id = `+strconv.FormatInt(customer, 10)); n != 0 {
			t.Error("the other tenant sees tenant 1's customer")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Background jobs see every tenant through an explicit bypass.
	err = dbscope.Bypass(e.appDB, func(conn *gorm.DB) error {
		if n := count(conn, `SELECT count(*) FROM customers WHERE tenant_id <> 1`); n == 0 {
			t.Error("bypass does not see other tenants' rows")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
