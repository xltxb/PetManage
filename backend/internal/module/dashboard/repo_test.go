package dashboard

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type sqlCaptureLogger struct {
	logger.Interface
	statements []string
}

func (l *sqlCaptureLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	stmt, _ := fc()
	l.statements = append(l.statements, stmt)
}

type noopConnector struct{}

func (noopConnector) Connect(context.Context) (driver.Conn, error) { return noopConn{}, nil }
func (noopConnector) Driver() driver.Driver                        { return noopDriver{} }

type noopDriver struct{}

func (noopDriver) Open(string) (driver.Conn, error) { return noopConn{}, nil }

type noopConn struct{}

func (noopConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("noop connection is dry-run only")
}
func (noopConn) Close() error              { return nil }
func (noopConn) Begin() (driver.Tx, error) { return nil, errors.New("noop connection is dry-run only") }

func newDryRunRepo(t *testing.T) (Repository, *sqlCaptureLogger) {
	t.Helper()
	capture := &sqlCaptureLogger{Interface: logger.Default.LogMode(logger.Silent)}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sql.OpenDB(noopConnector{})}), &gorm.Config{
		DryRun: true,
		Logger: capture,
	})
	if err != nil {
		t.Fatalf("open dry-run db: %v", err)
	}
	return NewRepository(db), capture
}

// tenantTables are the business tables these reports read; all carry tenant_id.
var tenantTables = map[string]bool{
	"settlements": true, "settlement_items": true, "appointments": true, "appointment_items": true,
	"boarding_orders": true, "customers": true, "membership_tiers": true, "pets": true, "stations": true,
	"products": true, "inventory": true, "service_offerings": true, "services": true, "service_categories": true,
}

// tableRefs finds "FROM/JOIN <table> [alias]" references in a statement.
var tableRefs = regexp.MustCompile(`(?i)(?:FROM|JOIN)\s+"?([a-z_]+)"?(?:\s+(?:AS\s+)?([a-z]+))?`)

// assertTenantScoped checks that every table referenced in every statement is
// filtered by tenant_id = 42 (via its alias, or bare when unaliased).
func assertTenantScoped(t *testing.T, name string, statements []string) {
	t.Helper()
	if len(statements) == 0 {
		t.Fatalf("%s: no SQL captured", name)
	}
	keywords := map[string]bool{"on": true, "where": true, "left": true, "join": true, "inner": true, "group": true, "order": true, "union": true}
	for _, stmt := range statements {
		var refs [][]string
		for _, m := range tableRefs.FindAllStringSubmatch(stmt, -1) {
			if tenantTables[m[1]] {
				refs = append(refs, m)
			}
		}
		if got := strings.Count(stmt, "tenant_id = 42"); got < len(refs) {
			t.Errorf("%s: %d table references but only %d tenant conditions in SQL: %s", name, len(refs), got, stmt)
		}
		for _, m := range refs {
			table, alias := m[1], strings.ToLower(m[2])
			want := "tenant_id = 42"
			if alias != "" && !keywords[alias] {
				want = alias + ".tenant_id = 42"
			}
			if !strings.Contains(stmt, want) {
				t.Errorf("%s: table %s (alias %q) not limited by %q in SQL: %s", name, table, alias, want, stmt)
			}
		}
	}
}

func TestRepoQueriesAreTenantScoped(t *testing.T) {
	for _, storeID := range []int64{0, 3} {
		cases := map[string]func(Repository){
			"GetRevenueToday":          func(r Repository) { r.GetRevenueToday(42, storeID, "Asia/Shanghai") },
			"GetAppointmentCountToday": func(r Repository) { r.GetAppointmentCountToday(42, storeID, "Asia/Shanghai") },
			"GetPetsInStore":           func(r Repository) { r.GetPetsInStore(42, storeID, "Asia/Shanghai") },
			"GetNewMembersToday":       func(r Repository) { r.GetNewMembersToday(42, storeID, "Asia/Shanghai") },
			"GetRevenueTrend":          func(r Repository) { r.GetRevenueTrend(42, storeID, 14, "Asia/Shanghai") },
			"GetTodayAppointments":     func(r Repository) { r.GetTodayAppointments(42, storeID, "Asia/Shanghai") },
			"GetPopularServices":       func(r Repository) { r.GetPopularServices(42, storeID, time.Now()) },
			"GetInventoryAlerts":       func(r Repository) { r.GetInventoryAlerts(42, storeID) },
			"GetMemberComposition":     func(r Repository) { r.GetMemberComposition(42, storeID) },
		}
		for name, call := range cases {
			repo, capture := newDryRunRepo(t)
			call(repo)
			assertTenantScoped(t, name, capture.statements)
			for _, stmt := range capture.statements {
				if storeID == 0 && strings.Contains(stmt, "store_id = ") {
					t.Errorf("%s: wildcard store must not filter by store, got SQL: %s", name, stmt)
				}
				if storeID == 3 && name != "GetMemberComposition" && !strings.Contains(stmt, "store_id = 3") {
					t.Errorf("%s: single store must filter by store, got SQL: %s", name, stmt)
				}
			}
		}
	}
}
