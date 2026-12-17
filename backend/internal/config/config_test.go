package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadFromEnv(t *testing.T) {
	os.Setenv("APP_ENV", "test")
	os.Setenv("HTTP_PORT", "9090")
	os.Setenv("DB_DSN", "postgres://test:test@localhost:5432/testdb?sslmode=disable")
	os.Setenv("REDIS_ADDR", "localhost:6380")
	os.Setenv("JWT_ACCESS_SECRET", "test-access")
	os.Setenv("JWT_REFRESH_SECRET", "test-refresh")
	os.Setenv("JWT_ACCESS_TTL", "15m")
	os.Setenv("JWT_REFRESH_TTL", "168h")
	os.Setenv("DEFAULT_TIMEZONE", "Asia/Shanghai")
	defer func() {
		for _, k := range []string{
			"APP_ENV", "HTTP_PORT", "DB_DSN", "REDIS_ADDR",
			"JWT_ACCESS_SECRET", "JWT_REFRESH_SECRET",
			"JWT_ACCESS_TTL", "JWT_REFRESH_TTL", "DEFAULT_TIMEZONE",
		} {
			os.Unsetenv(k)
		}
	}()

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.HTTPPort != "9090" {
		t.Errorf("HTTPPort = %q, want 9090", cfg.HTTPPort)
	}
	if cfg.DB.DSN != "postgres://test:test@localhost:5432/testdb?sslmode=disable" {
		t.Errorf("DB DSN mismatch: %q", cfg.DB.DSN)
	}
	if cfg.JWT.AccessTTL != 15*time.Minute {
		t.Errorf("AccessTTL = %v, want 15m", cfg.JWT.AccessTTL)
	}
	if cfg.JWT.RefreshTTL != 168*time.Hour {
		t.Errorf("RefreshTTL = %v, want 168h", cfg.JWT.RefreshTTL)
	}
}

func TestLoadMissingRequired(t *testing.T) {
	os.Clearenv()
	_, err := Load("")
	if err == nil {
		t.Error("expected error for missing DB_DSN, got nil")
	}
}

func TestDefaultValues(t *testing.T) {
	os.Setenv("DB_DSN", "postgres://localhost/test")
	os.Setenv("JWT_ACCESS_SECRET", "secret")
	os.Setenv("JWT_REFRESH_SECRET", "refresh")
	os.Setenv("REDIS_ADDR", "localhost:6379")
	defer os.Clearenv()

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.HTTPPort != "8080" {
		t.Errorf("default HTTPPort = %q, want 8080", cfg.HTTPPort)
	}
	if cfg.AppEnv != "dev" {
		t.Errorf("default AppEnv = %q, want dev", cfg.AppEnv)
	}
}

func TestDefaultTenantCode(t *testing.T) {
	for in, want := range map[string]string{"": "default", "none": "", "acme": "acme"} {
		if got := defaultTenantCode(in); got != want {
			t.Errorf("defaultTenantCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsProdAndSecretKeyValidation(t *testing.T) {
	for env, want := range map[string]bool{"prod": true, "production": true, "dev": false, "": false} {
		if got := (&Config{AppEnv: env}).IsProd(); got != want {
			t.Errorf("IsProd(%q) = %v", env, got)
		}
	}
	c := &Config{DB: DBConfig{DSN: "x"}, Redis: RedisConfig{Addr: "x"}, JWT: JWTConfig{AccessSecret: "a", RefreshSecret: "r"}}
	c.TenantSecretKey = "not-a-key"
	if err := c.validate(); err == nil {
		t.Fatal("a malformed TENANT_SECRET_KEY was accepted")
	}
	c.TenantSecretKey = ""
	if err := c.validate(); err != nil {
		t.Fatalf("no TENANT_SECRET_KEY should be allowed: %v", err)
	}
}
