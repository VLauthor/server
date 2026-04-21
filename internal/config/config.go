package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr         string
	DatabaseURL      string
	JWTSecret        string
	AccessTTL        time.Duration
	RefreshTTL       time.Duration
	CookieSecure     bool
	CORSOrigins      []string
	ShutdownTimeout  time.Duration
	DBMaxConns       int32
	DBMinConns       int32
	DBMaxConnIdle    time.Duration
	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
	HTTPIdleTimeout  time.Duration
}

func Load() (Config, error) {
	c := Config{
		HTTPAddr:         getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		JWTSecret:        os.Getenv("JWT_SECRET"),
		AccessTTL:        minutesEnv("ACCESS_TTL_MINUTES", 30),
		RefreshTTL:       daysEnv("REFRESH_TTL_DAYS", 14),
		CookieSecure:     boolEnv("COOKIE_SECURE", false),
		CORSOrigins: splitCSV(getenv(
			"CORS_ORIGINS",
			"http://localhost:4026,http://127.0.0.1:4026,http://localhost:3000,http://127.0.0.1:3000",
		)),
		ShutdownTimeout:  secondsEnv("SHUTDOWN_TIMEOUT_SECONDS", 15),
		DBMaxConns:       int32(intEnv("DB_MAX_CONNS", 20)),
		DBMinConns:       int32(intEnv("DB_MIN_CONNS", 0)),
		DBMaxConnIdle:    minutesEnv("DB_MAX_CONN_IDLE_MINUTES", 5),
		HTTPReadTimeout:  secondsEnv("HTTP_READ_TIMEOUT_SECONDS", 15),
		HTTPWriteTimeout: secondsEnv("HTTP_WRITE_TIMEOUT_SECONDS", 30),
		HTTPIdleTimeout:  secondsEnv("HTTP_IDLE_TIMEOUT_SECONDS", 120),
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	if c.JWTSecret == "" || len(c.JWTSecret) < 16 {
		return c, fmt.Errorf("JWT_SECRET must be set and at least 16 characters")
	}
	return c, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func boolEnv(k string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(k)))
	if v == "" {
		return def
	}
	return v == "1" || v == "true" || v == "yes"
}

func intEnv(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func minutesEnv(k string, def int) time.Duration {
	return time.Duration(intEnv(k, def)) * time.Minute
}

func daysEnv(k string, def int) time.Duration {
	return time.Duration(intEnv(k, def)) * 24 * time.Hour
}

func secondsEnv(k string, def int) time.Duration {
	return time.Duration(intEnv(k, def)) * time.Second
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
