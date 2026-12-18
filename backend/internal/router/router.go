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
	"pawprint/backend/internal/module/org"
	"pawprint/backend/internal/module/pet"
	"pawprint/backend/internal/module/platform"
	"pawprint/backend/internal/module/setting"
	"pawprint/backend/internal/module/settlement"
	"pawprint/backend/internal/module/wechatmp"
	"pawprint/backend/internal/module/wx"
	"pawprint/backend/internal/pkg/dbscope"
	"pawprint/backend/internal/pkg/secretbox"
	"pawprint/backend/internal/pkg/wechat"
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

	// Platform console (/api/platform): operators onboard and manage tenants.
	// Its tokens use their own key, so staff and platform tokens never mix.
	platformSvc := platform.NewService(platform.NewRepository(db), cfg.JWT.AccessSecret+"|platform")
	platform.RegisterRoutes(r.Group("/api/platform"), platform.NewHandler(platformSvc), loginLimit)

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

	// Business data is protected by row-level security (migration 000006):
	// every request works on its own connection, limited to its tenant, and
	// the services for the request are built on that connection.
	protected.Use(dbscope.Tenant(db))
	servicesFor := func(c *gin.Context) *services {
		if v, ok := c.Get(servicesKey); ok {
			return v.(*services)
		}
		conn := dbscope.From(c)
		if conn == nil {
			panic("router: request has no database scope")
		}
		svcs := newServices(conn, cfg, integrationSvc)
		c.Set(servicesKey, svcs)
		return svcs
	}

	notification.RegisterRoutes(protected, notification.NewScopedHandler(func(c *gin.Context) *notification.Service { return servicesFor(c).notification }), authSvc, idem)
	setting.RegisterRoutes(protected, setting.NewScopedHandler(func(c *gin.Context) *setting.Service { return servicesFor(c).setting }), authSvc, idem)
	dashboard.RegisterRoutes(protected, dashboard.NewScopedHandler(func(c *gin.Context) *dashboard.Service { return servicesFor(c).dashboard }), authSvc)
	appointment.RegisterRoutes(protected, appointment.NewScopedHandler(func(c *gin.Context) *appointment.Service { return servicesFor(c).appointment }), authSvc, idem)
	pet.RegisterRoutes(protected, pet.NewScopedHandler(func(c *gin.Context) *pet.Service { return servicesFor(c).pet }), authSvc, idem)
	member.RegisterRoutes(protected, member.NewScopedHandler(func(c *gin.Context) *member.Service { return servicesFor(c).member }), authSvc, idem)
	inventory.RegisterRoutes(protected, inventory.NewScopedHandler(func(c *gin.Context) *inventory.Service { return servicesFor(c).inventory }), authSvc, idem)
	settlement.RegisterRoutes(protected, settlement.NewScopedHandler(func(c *gin.Context) *settlement.Service { return servicesFor(c).settlement }), authSvc, idem)
	boarding.RegisterRoutes(protected, boarding.NewScopedHandler(func(c *gin.Context) *boarding.Service { return servicesFor(c).boarding }), authSvc, idem)
	analytics.RegisterRoutes(protected, analytics.NewScopedHandler(func(c *gin.Context) *analytics.Service { return servicesFor(c).analytics }), authSvc)
	org.RegisterRoutes(protected, org.NewScopedHandler(func(c *gin.Context) *org.Service { return servicesFor(c).org }), authSvc, idem)

	// WeChat mini-program routes (customer-facing). The tenant is known only
	// once the service has resolved the AppID, so the connection starts
	// unbound (it sees no tenant's rows) and is bound by the service.
	wxRoutes := v1.Group("", dbscope.Unbound(db))
	wx.RegisterRoutes(wxRoutes, wx.NewScopedHandler(func(c *gin.Context) *wx.Service {
		conn := dbscope.From(c)
		svcs := servicesFor(c)
		return wx.NewService(wx.NewRepository(conn), svcs.appointment,
			wx.WithSettings(svcs.setting),
			// Separate key from staff tokens so the two can never be swapped.
			wx.WithTokenSecret(cfg.JWT.AccessSecret+"|wx-customer"),
			// The tenant comes from the mini-program's AppID; the openid from
			// WeChat, with the tenant's own AppSecret.
			wx.WithIntegrations(integrationSvc),
			wx.WithSessionExchanger(wx.NewHTTPExchanger(cfg.WechatAPIBase)),
			wx.WithDevLogin(!cfg.IsProd()),
			wx.WithDefaultTenant(cfg.DefaultTenantCode),
			wx.WithTenantBinder(func(tenantID int64) error { return dbscope.SetTenant(conn, tenantID) }),
		)
	}), idem, loginLimit)

	// The official accounts' server callbacks (follow / unfollow events).
	// The tenant comes from the URL; the request is signed with the
	// tenant's server token.
	wechatmp.RegisterRoutes(v1.Group("", dbscope.Unbound(db)), integrationSvc, integrationSvc, wechat.New(cfg.WechatAPIBase))

	return r
}

const servicesKey = "router.services"

// services are one request's business services, all on the request's own
// database connection (and so within its tenant).
type services struct {
	notification *notification.Service
	setting      *setting.Service
	dashboard    *dashboard.Service
	appointment  *appointment.Service
	pet          *pet.Service
	member       *member.Service
	inventory    *inventory.Service
	settlement   *settlement.Service
	boarding     *boarding.Service
	analytics    *analytics.Service
	org          *org.Service
}

func newServices(db *gorm.DB, cfg *config.Config, integrations *integration.Service) *services {
	s := &services{}

	s.notification = notification.NewService(notification.NewRepository(db))
	s.notification.SetFeatureFlags(cfg.FeatureSMSEnabled, cfg.FeatureWechatEnabled)
	s.notification.SetChannelConfig(integrations)

	s.setting = setting.NewService(setting.NewRepository(db))
	s.dashboard = dashboard.NewService(dashboard.NewRepository(db), cfg.Timezone)
	s.appointment = appointment.NewService(appointment.NewRepository(db),
		appointment.WithNotifier(s.notification), appointment.WithSettings(s.setting))
	s.pet = pet.NewService(pet.NewRepository(db))
	s.member = member.NewService(member.NewRepository(db), member.WithSettings(s.setting))
	s.inventory = inventory.NewService(inventory.NewRepository(db),
		inventory.WithNotifier(s.notification), inventory.WithSettings(s.setting))

	// Every settlement operation writes settlement, member and inventory rows
	// through services bound to one transaction, so it commits all or nothing.
	settlementTxDeps := func(tx *gorm.DB) settlement.Deps {
		txRepo := settlement.NewRepository(tx)
		return settlement.Deps{
			Repo:    txRepo,
			Members: member.NewService(member.NewRepository(tx), member.WithSettings(s.setting)),
			Inventory: inventory.NewService(inventory.NewRepository(tx),
				inventory.WithNotifier(s.notification), inventory.WithSettings(s.setting)),
			Prints: txRepo,
		}
	}
	setRepo := settlement.NewRepository(db)
	s.settlement = settlement.NewService(
		setRepo,
		settlement.WithMemberEffects(s.member),
		settlement.WithInventoryEffects(s.inventory),
		settlement.WithPrintJobs(setRepo),
		settlement.WithTxRunner(func(fn func(settlement.Deps) error) error {
			return db.Transaction(func(tx *gorm.DB) error { return fn(settlementTxDeps(tx)) })
		}),
	)

	s.boarding = boarding.NewService(boarding.NewRepository(db),
		boarding.WithSettlementCreator(s.settlement),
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
	s.analytics = analytics.NewService(analytics.NewRepository(db))
	s.org = org.NewService(org.NewRepository(db))
	return s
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
