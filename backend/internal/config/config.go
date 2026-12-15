package config

import (
	"net/url"
	"strconv"
	"errors"
	"fmt"
	"net"
	"log"
	"net/netip"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// MinJWTSecretLength is 32 bytes (256 bits), the key size HS256 is designed for.
const MinJWTSecretLength = 32

var allowedSSLModes = map[string]bool{
	"disable": true, "allow": true, "prefer": true, "require": true, "verify-ca": true, "verify-full": true,
}

type Config struct {
	DBHost        string
	DBPort        string
	DBUser        string
	DBPassword    string
	DBName        string
	DBSSLMode     string
	JWTSecret     string
	GroqAPIKey    string
	SMTPHost      string
	SMTPPort      string
	SMTPEmail     string
	SMTPPassword  string
	UploadBaseURL string
	// FrontendURL is the website's address, used in links inside emails.
	FrontendURL string
	// AppEnv is "development" or "production". Production turns off the
	// GraphQL playground and schema introspection.
	AppEnv string
	// TrustedProxies is a comma-separated list of proxy IPs or CIDRs (e.g. a
	// load balancer). Only requests from these may set X-Forwarded-For.
	TrustedProxies string
	// RateLimitPerMinute is how many API requests one client IP may make per
	// minute (RATE_LIMIT_PER_MINUTE, default 100).
	RateLimitPerMinute int
	// UploadStorage is where uploaded images are kept: "disk" (the default,
	// one server only) or "postgres" (shared by several servers).
	UploadStorage string
	// RedisURL, when set (e.g. redis://redis:6379/0), makes the rate limit
	// shared by every API server instead of counted per server.
	RedisURL string
	// MetricsAddr, when set (e.g. :9090), serves Prometheus metrics at
	// /metrics on that address. Keep it off the public internet.
	MetricsAddr string
}

// IsProduction reports whether the server runs in production mode.
func (c *Config) IsProduction() bool { return c.AppEnv == "production" }

// RequestsPerMinute is the per-IP request limit, 100 unless configured.
func (c *Config) RequestsPerMinute() int {
	if c.RateLimitPerMinute > 0 {
		return c.RateLimitPerMinute
	}
	return 100
}

// TrustedProxyPrefixes parses TrustedProxies. A bare IP becomes a /32 or /128.
func (c *Config) TrustedProxyPrefixes() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(c.TrustedProxies, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES entry %q is not an IP or CIDR", part)
		}
		out = append(out, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
	}
	return out, nil
}

// Load reads the configuration from the environment (and .env if present)
// and validates it. It returns an error listing every problem at once, so
// the server refuses to start instead of running in an unsafe state.
func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, reading from OS environment instead")
	}

	cfg := &Config{
		DBHost:         env("DB_HOST", ""),
		DBPort:         env("DB_PORT", "5432"),
		DBUser:         env("DB_USER", ""),
		DBPassword:     os.Getenv("DB_PASSWORD"),
		DBName:         env("DB_NAME", ""),
		DBSSLMode:      env("DB_SSLMODE", "disable"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		GroqAPIKey:     os.Getenv("GROQ_API_KEY"),
		SMTPHost:       env("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:       env("SMTP_PORT", "587"),
		SMTPEmail:      os.Getenv("SMTP_EMAIL"),
		SMTPPassword:   os.Getenv("SMTP_PASSWORD"),
		UploadBaseURL:  env("UPLOAD_BASE_URL", "http://localhost:8080"),
		FrontendURL:    env("FRONTEND_URL", "http://localhost:5173"),
		AppEnv:         strings.ToLower(env("APP_ENV", "development")),
		TrustedProxies: os.Getenv("TRUSTED_PROXIES"),
		UploadStorage:  strings.ToLower(env("UPLOAD_STORAGE", "disk")),
		RedisURL:       env("REDIS_URL", ""),
		MetricsAddr:    env("METRICS_ADDR", ""),
	}
	if n, err := strconv.Atoi(env("RATE_LIMIT_PER_MINUTE", "100")); err == nil && n > 0 {
		cfg.RateLimitPerMinute = n
	} else {
		cfg.RateLimitPerMinute = -1 // reported by Validate
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// env returns the trimmed variable, or def when it is unset or blank.
func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Validate reports every configuration problem, joined into one error.
func (c *Config) Validate() error {
	var errs []error
	if c.RateLimitPerMinute < 0 || c.RateLimitPerMinute > 100000 {
		errs = append(errs, errors.New("RATE_LIMIT_PER_MINUTE must be a whole number from 1 to 100000"))
	}

	switch {
	case c.JWTSecret == "":
		errs = append(errs, errors.New("JWT_SECRET is not set: without it anyone could forge login tokens"))
	case len(c.JWTSecret) < MinJWTSecretLength:
		errs = append(errs, fmt.Errorf("JWT_SECRET is %d characters; it must be at least %d (generate one with: openssl rand -hex 32)",
			len(c.JWTSecret), MinJWTSecretLength))
	}

	for name, value := range map[string]string{"DB_HOST": c.DBHost, "DB_USER": c.DBUser, "DB_NAME": c.DBName} {
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is not set", name))
		}
	}
	if !allowedSSLModes[c.DBSSLMode] {
		errs = append(errs, fmt.Errorf("DB_SSLMODE %q is not valid; use disable, require, verify-ca or verify-full", c.DBSSLMode))
	}

	if c.UploadStorage != "" && c.UploadStorage != "disk" && c.UploadStorage != "postgres" {
		errs = append(errs, fmt.Errorf("UPLOAD_STORAGE %q is not valid; use disk or postgres", c.UploadStorage))
	}
	if c.RedisURL != "" {
		if u, err := url.Parse(c.RedisURL); err != nil || (u.Scheme != "redis" && u.Scheme != "rediss") || u.Host == "" {
			errs = append(errs, errors.New("REDIS_URL must look like redis://host:6379/0 (or rediss:// for TLS)"))
		}
	}
	if c.MetricsAddr != "" {
		if _, port, err := net.SplitHostPort(c.MetricsAddr); err != nil || port == "" {
			errs = append(errs, fmt.Errorf("METRICS_ADDR %q must look like :9090 or 127.0.0.1:9090", c.MetricsAddr))
		}
	}
	if c.AppEnv != "development" && c.AppEnv != "production" {
		errs = append(errs, fmt.Errorf("APP_ENV %q is not valid; use development or production", c.AppEnv))
	}
	if _, err := c.TrustedProxyPrefixes(); err != nil {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid configuration:\n  - %w", joinLines(errs))
	}
	return nil
}

func joinLines(errs []error) error {
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Error()
	}
	return errors.New(strings.Join(msgs, "\n  - "))
}
