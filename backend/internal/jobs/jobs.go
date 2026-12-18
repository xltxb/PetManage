// Package jobs runs the background work: the reminder scans (到店提醒
// visit_reminder, 疫苗到期 vaccine_due), the delivery of WeChat
// notifications, and the sync of official-account followers, for every
// tenant.
package jobs

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/config"
	"pawprint/backend/internal/module/integration"
	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/module/wechatmp"
	"pawprint/backend/internal/pkg/dbscope"
	"pawprint/backend/internal/pkg/secretbox"
	"pawprint/backend/internal/pkg/wechat"
)

// PostgreSQL advisory locks: with several servers on one database, one at
// a time runs each job.
const (
	lockReminders = 7_241_001
	lockDelivery  = 7_241_002
	lockFollowers = 7_241_003
)

// How often each job runs.
const (
	Interval         = 10 * time.Minute // reminder scans
	DeliveryInterval = 30 * time.Second // WeChat notifications
	FollowerInterval = 12 * time.Hour   // official-account followers
)

// Runner runs the jobs.
type Runner struct {
	db     *gorm.DB
	cfg    *config.Config
	loc    *time.Location
	apps   *integration.Service
	client *wechat.Client
}

func New(db *gorm.DB, cfg *config.Config) *Runner {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	box, err := secretbox.New(cfg.TenantSecretKey)
	if err != nil {
		box = &secretbox.Box{}
	}
	base := cfg.WechatAPIBase
	if base == "" {
		base = "https://api.weixin.qq.com"
	}
	return &Runner{
		db: db, cfg: cfg, loc: loc,
		// tenant_integrations is not under row-level security.
		apps:   integration.NewService(integration.NewRepository(db), box),
		client: wechat.New(base),
	}
}

// locked runs fn on a row-level-security bypass connection holding the
// advisory lock; ran is false when another server holds it.
func (r *Runner) locked(key int64, fn func(conn *gorm.DB) error) (ran bool, err error) {
	err = dbscope.Bypass(r.db, func(conn *gorm.DB) error {
		var got bool
		if err := conn.Raw(`SELECT pg_try_advisory_lock(?)`, key).Scan(&got).Error; err != nil {
			return err
		}
		if !got {
			return nil
		}
		defer conn.Exec(`SELECT pg_advisory_unlock(?)`, key)
		ran = true
		return fn(conn)
	})
	return ran, err
}

// Result counts what one reminder run reminded of.
type Result struct {
	Ran      bool // false: another server holds the lock
	Visits   int
	Vaccines int
}

// RunOnce runs both reminder scans once. The scans read every tenant's
// rows and send each reminder under the row's own tenant. Each appointment
// and vaccine record is reminded of once: a scan skips what already has a
// log.
func (r *Runner) RunOnce(now time.Time) (Result, error) {
	var res Result
	ran, err := r.locked(lockReminders, func(conn *gorm.DB) error {
		svc := notification.NewService(notification.NewRepository(conn))
		svc.SetFeatureFlags(r.cfg.FeatureSMSEnabled, r.cfg.FeatureWechatEnabled)
		svc.SetChannelConfig(r.apps)
		svc.SetLocation(r.loc)
		var err error
		if res.Visits, err = svc.ScanVisitReminders(now); err != nil {
			return err
		}
		res.Vaccines, err = svc.ScanVaccineDue(now)
		return err
	})
	res.Ran = ran
	return res, err
}

// DeliverOnce sends the WeChat notifications that are due.
func (r *Runner) DeliverOnce(now time.Time) (notification.DeliveryResult, bool, error) {
	var res notification.DeliveryResult
	ran, err := r.locked(lockDelivery, func(conn *gorm.DB) error {
		d := notification.NewDeliverer(notification.NewDeliveryRepository(conn), r.apps, r.client, r.loc)
		var err error
		res, err = d.DeliverDue(now, 200)
		return err
	})
	return res, ran, err
}

// SyncFollowersOnce records every tenant's official-account followers.
// One tenant's failure does not stop the others.
func (r *Runner) SyncFollowersOnce(now time.Time) (int, bool, error) {
	seen := 0
	ran, err := r.locked(lockFollowers, func(conn *gorm.DB) error {
		tenants, err := wechatmp.TenantsWithAccount(conn)
		if err != nil {
			return err
		}
		repo := wechatmp.NewRepo(conn)
		for _, t := range tenants {
			n, err := wechatmp.Sync(repo, r.apps, r.client, t, now)
			if err != nil {
				log.Printf("follower sync, tenant %d: %v", t, err)
			}
			seen += n
		}
		return nil
	})
	return seen, ran, err
}

// Start runs each job shortly after start and then at its interval until
// ctx ends.
func (r *Runner) Start(ctx context.Context) {
	every(ctx, 30*time.Second, Interval, func() {
		res, err := r.RunOnce(time.Now())
		switch {
		case err != nil:
			log.Printf("reminder jobs: %v", err)
		case res.Ran && res.Visits+res.Vaccines > 0:
			log.Printf("reminder jobs: %d visit reminders, %d vaccine reminders", res.Visits, res.Vaccines)
		}
	})
	every(ctx, 45*time.Second, DeliveryInterval, func() {
		res, _, err := r.DeliverOnce(time.Now())
		switch {
		case err != nil:
			log.Printf("wechat delivery: %v", err)
		case res.Sent+res.Skipped+res.Retried+res.Failed > 0:
			log.Printf("wechat delivery: %d sent, %d skipped, %d to retry, %d failed", res.Sent, res.Skipped, res.Retried, res.Failed)
		}
	})
	every(ctx, time.Minute, FollowerInterval, func() {
		if n, ran, err := r.SyncFollowersOnce(time.Now()); err != nil {
			log.Printf("follower sync: %v", err)
		} else if ran && n > 0 {
			log.Printf("follower sync: %d followers", n)
		}
	})
}

func every(ctx context.Context, first, interval time.Duration, fn func()) {
	go func() {
		timer := time.NewTimer(first)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			fn()
			timer.Reset(interval)
		}
	}()
}
