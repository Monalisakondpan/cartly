package config

import (
	"errors"
	"fmt"
	"log"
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
	SMTPEmail     string
	SMTPPassword  string
	UploadBaseURL string
	// FrontendURL is the website's address, used in links inside emails.
	FrontendURL string
}

// Load reads the configuration from the environment (and .env if present)
// and validates it. It returns an error listing every problem at once, so
// the server refuses to start instead of running in an unsafe state.
func Load() (*Config, error) {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, reading from OS environment instead")
	}

	cfg := &Config{
		DBHost:        env("DB_HOST", ""),
		DBPort:        env("DB_PORT", "5432"),
		DBUser:        env("DB_USER", ""),
		DBPassword:    os.Getenv("DB_PASSWORD"),
		DBName:        env("DB_NAME", ""),
		DBSSLMode:     env("DB_SSLMODE", "disable"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		GroqAPIKey:    os.Getenv("GROQ_API_KEY"),
		SMTPEmail:     os.Getenv("SMTP_EMAIL"),
		SMTPPassword:  os.Getenv("SMTP_PASSWORD"),
		UploadBaseURL: env("UPLOAD_BASE_URL", "http://localhost:8080"),
		FrontendURL:   env("FRONTEND_URL", "http://localhost:5173"),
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
