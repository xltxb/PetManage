package config

import (
	"fmt"
	"os"
	"time"

	"pawprint/backend/internal/pkg/secretbox"
)

// Config holds all application configuration.
type Config struct {
	AppEnv   string
	HTTPPort string
	DB       DBConfig
	Redis    RedisConfig
	JWT      JWTConfig
	Timezone string

	// DefaultTenantCode is used when a login names no tenant, so that a
	// single-merchant installation keeps working without tenant codes.
	// Set DEFAULT_TENANT_CODE to "none" to make every login name its tenant.
	DefaultTenantCode string

	// TenantSecretKey (TENANT_SECRET_KEY) encrypts tenants' WeChat and SMS
	// secrets: 32 bytes in base64 or hex.
	TenantSecretKey string
	// WechatAPIBase is WeChat's API server (WECHAT_API_BASE, for tests).
	WechatAPIBase string
	// Env* are the old single-merchant credentials; at startup they are
	// copied into the default tenant once, if it has none yet.
	EnvWechatMiniAppID, EnvWechatMiniSecret string
	EnvWechatMpAppID, EnvWechatMpSecret     string
	EnvSMSProvider, EnvSMSAccessKey         string
	EnvSMSSecret, EnvSMSSign                string

	FeatureSMSEnabled bool
	// SchedulerEnabled runs the reminder jobs in this process
	// (SCHEDULER_ENABLED, default true).
	SchedulerEnabled     bool
	FeatureWechatEnabled bool
	FeatureOnlineBooking bool
}

type DBConfig struct {
	DSN string
}

type RedisConfig struct {
	Addr string
}

type JWTConfig struct {
	AccessSecret  string
	RefreshSecret string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
}

// Load reads configuration from environment variables.
func Load(configPath string) (*Config, error) {
	cfg := &Config{
		AppEnv:   getEnv("APP_ENV", "dev"),
		HTTPPort: getEnv("HTTP_PORT", "8080"),
		DB: DBConfig{
			DSN: os.Getenv("DB_DSN"),
		},
		Redis: RedisConfig{
			Addr: getEnv("REDIS_ADDR", "localhost:6379"),
		},
		JWT: JWTConfig{
			AccessSecret:  os.Getenv("JWT_ACCESS_SECRET"),
			RefreshSecret: os.Getenv("JWT_REFRESH_SECRET"),
		},
		Timezone: getEnv("DEFAULT_TIMEZONE", "Asia/Shanghai"),

		DefaultTenantCode: defaultTenantCode(os.Getenv("DEFAULT_TENANT_CODE")),
		TenantSecretKey:   os.Getenv("TENANT_SECRET_KEY"),
		WechatAPIBase:     getEnv("WECHAT_API_BASE", "https://api.weixin.qq.com"),

		EnvWechatMiniAppID:  os.Getenv("WECHAT_MINI_APPID"),
		EnvWechatMiniSecret: os.Getenv("WECHAT_MINI_SECRET"),
		EnvWechatMpAppID:    os.Getenv("WECHAT_MP_APPID"),
		EnvWechatMpSecret:   os.Getenv("WECHAT_MP_SECRET"),
		EnvSMSProvider:      os.Getenv("SMS_PROVIDER"),
		EnvSMSAccessKey:     os.Getenv("SMS_ACCESS_KEY"),
		EnvSMSSecret:        os.Getenv("SMS_SECRET"),
		EnvSMSSign:          os.Getenv("SMS_SIGN"),

		FeatureSMSEnabled:    getEnvBool("FEATURE_SMS_ENABLED", false),
		FeatureWechatEnabled: getEnvBool("FEATURE_WECHAT_ENABLED", false),
		FeatureOnlineBooking: getEnvBool("FEATURE_ONLINE_BOOKING_ENABLED", true),
		SchedulerEnabled:     getEnvBool("SCHEDULER_ENABLED", true),
	}

	// Parse TTLs
	if v := os.Getenv("JWT_ACCESS_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("invalid JWT_ACCESS_TTL: %w", err)
		}
		cfg.JWT.AccessTTL = d
	} else {
		cfg.JWT.AccessTTL = 2 * time.Hour
	}

	if v := os.Getenv("JWT_REFRESH_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return nil, fmt.Errorf("invalid JWT_REFRESH_TTL: %w", err)
		}
		cfg.JWT.RefreshTTL = d
	} else {
		cfg.JWT.RefreshTTL = 720 * time.Hour
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.DB.DSN == "" {
		return fmt.Errorf("DB_DSN is required")
	}
	if c.JWT.AccessSecret == "" {
		return fmt.Errorf("JWT_ACCESS_SECRET is required")
	}
	if c.JWT.RefreshSecret == "" {
		return fmt.Errorf("JWT_REFRESH_SECRET is required")
	}
	if c.Redis.Addr == "" {
		return fmt.Errorf("REDIS_ADDR is required")
	}
	if _, err := secretbox.New(c.TenantSecretKey); err != nil {
		return err
	}
	return nil
}

// IsProd reports a production environment (APP_ENV prod or production).
// Production refuses mini-program requests without an AppID and logins
// that skip WeChat.
func (c *Config) IsProd() bool {
	return c.AppEnv == "prod" || c.AppEnv == "production"
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

// defaultTenantCode reads DEFAULT_TENANT_CODE: unset means the tenant that
// migration 000004 creates for existing data, "none" means no default.
func defaultTenantCode(v string) string {
	switch v {
	case "":
		return "default"
	case "none":
		return ""
	}
	return v
}

func getEnvBool(key string, defaultVal bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal
	}
	return v == "true" || v == "1" || v == "yes"
}
