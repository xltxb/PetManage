package router

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"pawprint/backend/internal/config"
	"pawprint/backend/internal/middleware"
	"pawprint/backend/internal/module/analytics"
	"pawprint/backend/internal/module/appointment"
	"pawprint/backend/internal/module/auth"
	"pawprint/backend/internal/module/boarding"
	"pawprint/backend/internal/module/dashboard"
	"pawprint/backend/internal/module/integration"
	"pawprint/backend/internal/module/inventory"
	"pawprint/backend/internal/module/member"
	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/module/pet"
	"pawprint/backend/internal/module/setting"
	"pawprint/backend/internal/module/settlement"
	"pawprint/backend/internal/module/wx"
	"pawprint/backend/internal/pkg/secretbox"
)

func Setup(db *gorm.DB, cfg *config.Config) *gin.Engine {
	r := gin.New()

	// Global middleware (order matters)
	r.Use(middleware.TraceID())
	r.Use(middleware.RequestLogger())
	r.Use(middleware.Recovery())
	r.Use(middleware.ErrorHandler())
	r.Use(middleware.CORS())

	// Health checks (no auth required)
	r.GET("/healthz", healthCheck(db))
	r.GET("/readyz", readyCheck(db))

	// API v1 group
	v1 := r.Group("/api/v1")
	rdb := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr})
	idem := middleware.Idempotency(rdb)
	// Per-IP limit on credential endpoints; per-account lockout is in auth.Login.
	loginLimit := middleware.RateLimiter(rdb, "login", 20, time.Minute)

	// Auth routes (public)
	authRepo := auth.NewRepository(db)
	authSvc := auth.NewService(authRepo, cfg.JWT.AccessSecret, cfg.JWT.RefreshSecret,
		auth.WithDefaultTenant(cfg.DefaultTenantCode))
	authHandler := auth.NewHandler(authSvc)
	authRequired := middleware.AuthRequired(authSvc)
	tenantScope := middleware.TenantScope(authSvc)
	auth.RegisterRoutes(v1, authHandler, loginLimit, authRequired, tenantScope)

	// Protected routes (require JWT + active tenant + store scope)
	protected := v1.Group("")
	protected.Use(authRequired)
	protected.Use(tenantScope)
	protected.Use(middleware.StoreScope(authSvc))

	// Tenants' own WeChat / SMS credentials (encrypted).
	box, err := secretbox.New(cfg.TenantSecretKey)
	if err != nil {
		// config.Load validates the key; a hand-built config may not have.
		slog.Error("TENANT_SECRET_KEY unusable; tenant secrets cannot be stored", "error", err)
		box = &secretbox.Box{}
	}
	integrationSvc := integration.NewService(integration.NewRepository(db), box)
	integration.RegisterRoutes(protected, integration.NewHandler(integrationSvc), authSvc)
	importEnvCredentials(cfg, integrationSvc)

	// Notification
	notifRepo := notification.NewRepository(db)
	notifSvc := notification.NewService(notifRepo)
	notifSvc.SetFeatureFlags(cfg.FeatureSMSEnabled, cfg.FeatureWechatEnabled)
	notifSvc.SetChannelConfig(integrationSvc)
	notifHandler := notification.NewHandler(notifSvc)
	notification.RegisterRoutes(protected, notifHandler, authSvc, idem)

	// Settings
	settingRepo := setting.NewRepository(db)
	settingSvc := setting.NewService(settingRepo)
	settingHandler := setting.NewHandler(settingSvc)
	setting.RegisterRoutes(protected, settingHandler, authSvc, idem)

	// Dashboard
	dashRepo := dashboard.NewRepository(db)
	dashSvc := dashboard.NewService(dashRepo, cfg.Timezone)
	dashHandler := dashboard.NewHandler(dashSvc)
	dashboard.RegisterRoutes(protected, dashHandler, authSvc)

	// Appointment
	apptRepo := appointment.NewRepository(db)
	apptSvc := appointment.NewService(apptRepo, appointment.WithNotifier(notifSvc), appointment.WithSettings(settingSvc))
	apptHandler := appointment.NewHandler(apptSvc)
	appointment.RegisterRoutes(protected, apptHandler, authSvc, idem)

	// WeChat mini-program routes (customer-facing)
	wxRepo := wx.NewRepository(db)
	wxSvc := wx.NewService(wxRepo, apptSvc,
		wx.WithSettings(settingSvc),
		// Separate key from staff tokens so the two can never be swapped.
		wx.WithTokenSecret(cfg.JWT.AccessSecret+"|wx-customer"),
		// The tenant comes from the mini-program's AppID; the openid from
		// WeChat, with the tenant's own AppSecret.
		wx.WithIntegrations(integrationSvc),
		wx.WithSessionExchanger(wx.NewHTTPExchanger(cfg.WechatAPIBase)),
		wx.WithDevLogin(!cfg.IsProd()),
	)
	wxHandler := wx.NewHandler(wxSvc)
	wx.RegisterRoutes(v1, wxHandler, idem, loginLimit)

	// Pet
	petRepo := pet.NewRepository(db)
	petSvc := pet.NewService(petRepo)
	petHandler := pet.NewHandler(petSvc)
	pet.RegisterRoutes(protected, petHandler, authSvc, idem)

	// Member
	memberRepo := member.NewRepository(db)
	memberSvc := member.NewService(memberRepo, member.WithSettings(settingSvc))
	memberHandler := member.NewHandler(memberSvc)
	member.RegisterRoutes(protected, memberHandler, authSvc, idem)

	// Inventory
	invRepo := inventory.NewRepository(db)
	invSvc := inventory.NewService(invRepo, inventory.WithNotifier(notifSvc), inventory.WithSettings(settingSvc))
	invHandler := inventory.NewHandler(invSvc)
	inventory.RegisterRoutes(protected, invHandler, authSvc, idem)

	// Settlement
	setRepo := settlement.NewRepository(db)
	// Every settlement operation writes settlement, member and inventory rows
	// through services bound to one transaction, so it commits all or nothing.
	settlementTxDeps := func(tx *gorm.DB) settlement.Deps {
		txRepo := settlement.NewRepository(tx)
		return settlement.Deps{
			Repo:    txRepo,
			Members: member.NewService(member.NewRepository(tx), member.WithSettings(settingSvc)),
			Inventory: inventory.NewService(inventory.NewRepository(tx),
				inventory.WithNotifier(notifSvc), inventory.WithSettings(settingSvc)),
			Prints: txRepo,
		}
	}
	settlementTxRunner := func(fn func(settlement.Deps) error) error {
		return db.Transaction(func(tx *gorm.DB) error { return fn(settlementTxDeps(tx)) })
	}
	setSvc := settlement.NewService(
		setRepo,
		settlement.WithMemberEffects(memberSvc),
		settlement.WithInventoryEffects(invSvc),
		settlement.WithPrintJobs(setRepo),
		settlement.WithTxRunner(settlementTxRunner),
	)
	setHandler := settlement.NewHandler(setSvc)
	settlement.RegisterRoutes(protected, setHandler, authSvc, idem)

	// Boarding
	boardingRepo := boarding.NewRepository(db)
	boardingSvc := boarding.NewService(boardingRepo,
		boarding.WithSettlementCreator(setSvc),
		// Check-out creates its settlement inside the order's transaction.
		boarding.WithTxRunner(func(fn func(boarding.Repository, boarding.SettlementCreator) error) error {
			return db.Transaction(func(tx *gorm.DB) error {
				txSettlements := settlement.NewService(settlement.NewRepository(tx),
					settlement.WithTxRunner(func(inner func(settlement.Deps) error) error {
						return inner(settlementTxDeps(tx))
					}),
				)
				return fn(boarding.NewRepository(tx), txSettlements)
			})
		}),
	)
	boardingHandler := boarding.NewHandler(boardingSvc)
	boarding.RegisterRoutes(protected, boardingHandler, authSvc, idem)

	// Analytics
	analyticsRepo := analytics.NewRepository(db)
	analyticsSvc := analytics.NewService(analyticsRepo)
	analyticsHandler := analytics.NewHandler(analyticsSvc)
	analytics.RegisterRoutes(protected, analyticsHandler, authSvc)

	return r
}

// importEnvCredentials copies the old single-merchant WECHAT_* / SMS_*
// environment variables into the default tenant, once.
func importEnvCredentials(cfg *config.Config, svc *integration.Service) {
	done, err := svc.ImportFromEnv(cfg.DefaultTenantCode, []integration.EnvCredentials{
		{Kind: integration.KindWechatMini, AppID: cfg.EnvWechatMiniAppID, Secret: cfg.EnvWechatMiniSecret},
		{Kind: integration.KindWechatMp, AppID: cfg.EnvWechatMpAppID, Secret: cfg.EnvWechatMpSecret},
		{Kind: integration.KindSMS, AppID: cfg.EnvSMSAccessKey, Secret: cfg.EnvSMSSecret,
			Extra: map[string]string{"provider": cfg.EnvSMSProvider, "sign": cfg.EnvSMSSign}},
	})
	if err != nil {
		slog.Warn("credentials from the environment not imported", "error", err)
	}
	if len(done) > 0 {
		slog.Info("credentials imported from the environment into the default tenant", "kinds", done, "tenant", cfg.DefaultTenantCode)
	}
}

func healthCheck(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			c.JSON(503, gin.H{"status": "unhealthy", "error": "db connection lost"})
			return
		}
		if err := sqlDB.Ping(); err != nil {
			c.JSON(503, gin.H{"status": "unhealthy", "error": "db ping failed"})
			return
		}
		c.JSON(200, gin.H{"status": "healthy"})
	}
}

func readyCheck(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			c.JSON(503, gin.H{"status": "not ready"})
			return
		}
		if err := sqlDB.Ping(); err != nil {
			c.JSON(503, gin.H{"status": "not ready", "error": "db unreachable"})
			return
		}
		var count int64
		if err := db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_name = 'stores'").Scan(&count).Error; err != nil || count == 0 {
			c.JSON(503, gin.H{"status": "not ready", "error": "migrations not applied"})
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	}
}
