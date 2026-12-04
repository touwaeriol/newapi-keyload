package common

import (
	"os"
	"strconv"
	"strings"
)

// Config is loaded from environment variables once at startup (see .env.example).
type Config struct {
	Port            int
	GinMode         string
	Debug           bool
	SQLDSN          string // PostgreSQL DSN, e.g. postgres://user:pass@host:5432/db?sslmode=disable
	RedisConnString string // redis://[:password@]host:6379/0; empty disables Redis
	SessionSecret   string // signs login session cookies
	CryptoSecret    string // key material for encrypting site credentials at rest
	SyncEnabled     bool   // run the scheduled remote-status sync jobs
	// SessionCookieSecure marks login cookies Secure (HTTPS only). Turn off only for plain-HTTP local runs.
	SessionCookieSecure bool
	// InitialAdminUsername / InitialAdminPassword create the first admin when no admin exists yet.
	InitialAdminUsername string
	InitialAdminPassword string
}

var AppConfig Config

func GetEnvOrDefault(key string, def string) string {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}

func GetEnvOrDefaultInt(key string, def int) int {
	v := GetEnvOrDefault(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		SysError("invalid int env " + key + "=" + v + ", using default")
		return def
	}
	return n
}

func GetEnvOrDefaultBool(key string, def bool) bool {
	v := GetEnvOrDefault(key, "")
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		SysError("invalid bool env " + key + "=" + v + ", using default")
		return def
	}
	return b
}

// LoadConfig reads AppConfig from the environment.
func LoadConfig() Config {
	AppConfig = Config{
		Port:            GetEnvOrDefaultInt("PORT", 3000),
		GinMode:         GetEnvOrDefault("GIN_MODE", "release"),
		Debug:           GetEnvOrDefaultBool("DEBUG", false),
		SQLDSN:          GetEnvOrDefault("SQL_DSN", ""),
		RedisConnString: GetEnvOrDefault("REDIS_CONN_STRING", ""),
		SessionSecret:   GetEnvOrDefault("SESSION_SECRET", ""),
		CryptoSecret:    GetEnvOrDefault("CRYPTO_SECRET", ""),
		SyncEnabled:     GetEnvOrDefaultBool("SYNC_ENABLED", true),

		SessionCookieSecure:  GetEnvOrDefaultBool("SESSION_COOKIE_SECURE", false),
		InitialAdminUsername: GetEnvOrDefault("INITIAL_ADMIN_USERNAME", ""),
		InitialAdminPassword: os.Getenv("INITIAL_ADMIN_PASSWORD"),
	}
	return AppConfig
}
