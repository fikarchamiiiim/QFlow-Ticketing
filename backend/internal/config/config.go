package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds application runtime configuration loaded from environment variables.
type Config struct {
	AppEnv            string
	AppPort           string
	DatabaseURL       string
	RedisAddr         string
	RedisPassword     string
	MQTTBrokerURL     string
	MQTTUsername      string
	MQTTPassword      string
	JWTSecret         string
	JWTAccessTTL      time.Duration
	JWTRefreshTTL     time.Duration
	CookieSecure      bool
	RateLimitKioskMin int
	RateLimitTrackMin int
	TrustedProxies    []string
	OpenAPISpecPath   string
}

// Load reads .env files if present, parses environment variables, and validates required fields.
func Load() (*Config, error) {
	_ = godotenv.Load(".env", "../.env")

	accessTTL, err := parseDurationEnv("JWT_ACCESS_TTL", 15*time.Minute)
	if err != nil {
		return nil, err
	}
	refreshTTL, err := parseDurationEnv("JWT_REFRESH_TTL", 7*24*time.Hour)
	if err != nil {
		return nil, err
	}
	cookieSecure, err := parseBoolEnv("COOKIE_SECURE", false)
	if err != nil {
		return nil, err
	}

	rateLimitKiosk, err := parseIntEnv("RATE_LIMIT_KIOSK_PER_MIN", 30)
	if err != nil {
		return nil, err
	}
	rateLimitTrack, err := parseIntEnv("RATE_LIMIT_TRACK_PER_MIN", 60)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		AppEnv:            getEnv("APP_ENV", "development"),
		AppPort:           getEnv("APP_PORT", "8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		RedisAddr:         getEnv("REDIS_ADDR", "localhost:6380"),
		RedisPassword:     os.Getenv("REDIS_PASSWORD"),
		MQTTBrokerURL:     getEnv("MQTT_BROKER_URL", "tcp://localhost:1883"),
		MQTTUsername:      os.Getenv("MQTT_USERNAME"),
		MQTTPassword:      os.Getenv("MQTT_PASSWORD"),
		JWTSecret:         os.Getenv("JWT_SECRET"),
		JWTAccessTTL:      accessTTL,
		JWTRefreshTTL:     refreshTTL,
		CookieSecure:      cookieSecure,
		RateLimitKioskMin: rateLimitKiosk,
		RateLimitTrackMin: rateLimitTrack,
		TrustedProxies:    parseCSVEnv("TRUSTED_PROXIES"),
		OpenAPISpecPath:   getEnv("OPENAPI_SPEC_PATH", ""),
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate checks that mandatory runtime configuration values are present and sensible.
func (c *Config) Validate() error {
	port, err := strconv.Atoi(c.AppPort)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("APP_PORT must be a valid port between 1 and 65535")
	}
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if c.RedisAddr == "" {
		return errors.New("REDIS_ADDR is required")
	}
	if len(c.JWTSecret) < 16 {
		return errors.New("JWT_SECRET must be at least 16 characters")
	}
	if c.JWTAccessTTL <= 0 || c.JWTRefreshTTL <= 0 {
		return errors.New("JWT TTL values must be positive")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseDurationEnv(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %s: %w", key, err)
	}
	return d, nil
}

func parseBoolEnv(key string, fallback bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("invalid bool for %s: %w", key, err)
	}
	return b, nil
}

func parseCSVEnv(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseIntEnv(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid positive integer for %s: %q", key, v)
	}
	return n, nil
}
