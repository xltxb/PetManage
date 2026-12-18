package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"pawprint/backend/internal/config"
	"pawprint/backend/internal/jobs"
	"pawprint/backend/internal/pkg/dbscope"
	"pawprint/backend/internal/router"
)

func main() {
	// Load configuration
	cfg, err := config.Load("")
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Connect to PostgreSQL
	db, err := gorm.Open(postgres.Open(cfg.DB.DSN), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Warn),
	})
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("failed to get underlying DB: %v", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)

	// Row-level security does not bind superusers or BYPASSRLS roles.
	if bypass, err := dbscope.RoleBypassesRLS(db); err != nil {
		log.Printf("WARNING: cannot check the database role: %v", err)
	} else if bypass {
		log.Printf("WARNING: the database role in DB_DSN is a superuser or has BYPASSRLS, so row-level " +
			"security does not apply and tenant isolation rests on the application alone. " +
			"Connect as an ordinary role (backend/deploy/app_role.sql).")
	}

	// Setup router
	r := router.Setup(db, cfg)

	// Reminder jobs (到店提醒、疫苗到期). With several servers, an advisory
	// lock lets one run them at a time; SCHEDULER_ENABLED=false turns them off.
	ctx, stopJobs := context.WithCancel(context.Background())
	defer stopJobs()
	if cfg.SchedulerEnabled {
		jobs.New(db, cfg).Start(ctx)
	}

	// Graceful shutdown
	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		<-quit
		log.Println("shutting down server...")
		stopJobs()
		sqlDB.Close()
		os.Exit(0)
	}()

	addr := fmt.Sprintf(":%s", cfg.HTTPPort)
	log.Printf("PawPrint server starting on %s (env=%s)", addr, cfg.AppEnv)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
