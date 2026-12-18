// Package jobs runs the background reminder scans: 到店提醒 (visit_reminder)
// and 疫苗到期 (vaccine_due), for every tenant.
package jobs

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/config"
	"pawprint/backend/internal/module/integration"
	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/pkg/dbscope"
)

// lockKey is the PostgreSQL advisory lock that lets one server at a time
// run the scans when several share the database.
const lockKey = 7_241_001

// Interval is how often the scans run.
const Interval = 10 * time.Minute

// Runner runs the reminder scans.
type Runner struct {
	db  *gorm.DB
	cfg *config.Config
	loc *time.Location
}

func New(db *gorm.DB, cfg *config.Config) *Runner {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return &Runner{db: db, cfg: cfg, loc: loc}
}

// Result counts what one run reminded of.
type Result struct {
	Ran      bool // false: another server holds the lock
	Visits   int
	Vaccines int
}

// RunOnce runs both scans once. The scans read every tenant's rows (on a
// row-level-security bypass connection) and send each reminder under the
// row's own tenant. Each appointment and vaccine record is reminded of
// once: a scan skips what already has a log.
func (r *Runner) RunOnce(now time.Time) (Result, error) {
	var res Result
	err := dbscope.Bypass(r.db, func(conn *gorm.DB) error {
		var got bool
		if err := conn.Raw(`SELECT pg_try_advisory_lock(?)`, lockKey).Scan(&got).Error; err != nil {
			return err
		}
		if !got {
			return nil
		}
		defer conn.Exec(`SELECT pg_advisory_unlock(?)`, lockKey)
		res.Ran = true

		svc := notification.NewService(notification.NewRepository(conn))
		svc.SetFeatureFlags(r.cfg.FeatureSMSEnabled, r.cfg.FeatureWechatEnabled)
		// Configured only reads whether an account is set up; no secret is
		// decrypted, so no key is needed.
		svc.SetChannelConfig(integration.NewService(integration.NewRepository(conn), nil))
		svc.SetLocation(r.loc)

		var err error
		if res.Visits, err = svc.ScanVisitReminders(now); err != nil {
			return err
		}
		res.Vaccines, err = svc.ScanVaccineDue(now)
		return err
	})
	return res, err
}

// Start runs the scans shortly after start and then every Interval until
// ctx ends.
func (r *Runner) Start(ctx context.Context) {
	go func() {
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			res, err := r.RunOnce(time.Now())
			switch {
			case err != nil:
				log.Printf("reminder jobs: %v", err)
			case res.Ran && res.Visits+res.Vaccines > 0:
				log.Printf("reminder jobs: %d visit reminders, %d vaccine reminders", res.Visits, res.Vaccines)
			}
			timer.Reset(Interval)
		}
	}()
}
