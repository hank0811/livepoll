// Package config reads settings from environment variables and refuses to
// start the server when a required one is missing or unsafe.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Env                   string
	Port                  string
	MongoURI              string
	MongoDatabase         string
	RedisURL              string
	RedisPrefix           string
	JWTSecret             []byte
	JWTTTL                time.Duration
	VoterSecret           []byte
	AllowedOrigins        []string
	TrustedPlatformHeader string
	VoteLimitPerMinute    int
	AuthLimitPerMinute    int
}

const minSecretLength = 32

// Load reads the environment. A local .env file is used when present, and real
// environment variables always win over it.
func Load() (Config, error) {
	_ = godotenv.Load()

	var errs []error
	required := func(key string) string {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return v
	}
	secret := func(key string) []byte {
		v := required(key)
		if v != "" && len(v) < minSecretLength {
			errs = append(errs, fmt.Errorf("%s must be at least %d characters", key, minSecretLength))
		}
		return []byte(v)
	}
	positiveInt := func(key string, fallback int) int {
		raw := os.Getenv(key)
		if raw == "" {
			return fallback
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("%s must be a positive whole number", key))
			return fallback
		}
		return n
	}

	cfg := Config{
		Env:                   optional("APP_ENV", "development"),
		Port:                  optional("PORT", "8080"),
		MongoURI:              required("MONGODB_URI"),
		MongoDatabase:         optional("MONGODB_DATABASE", "livepoll"),
		RedisURL:              required("REDIS_URL"),
		RedisPrefix:           optional("REDIS_PREFIX", "livepoll"),
		JWTSecret:             secret("JWT_SECRET"),
		JWTTTL:                time.Duration(positiveInt("JWT_TTL_HOURS", 24)) * time.Hour,
		VoterSecret:           secret("VOTER_SECRET"),
		TrustedPlatformHeader: os.Getenv("TRUSTED_PLATFORM_HEADER"),
		VoteLimitPerMinute:    positiveInt("VOTE_LIMIT_PER_MINUTE", 300),
		AuthLimitPerMinute:    positiveInt("AUTH_LIMIT_PER_MINUTE", 20),
	}
	if len(cfg.JWTSecret) > 0 && string(cfg.JWTSecret) == string(cfg.VoterSecret) {
		errs = append(errs, errors.New("JWT_SECRET and VOTER_SECRET must be different"))
	}

	for _, raw := range strings.Split(required("ALLOWED_ORIGINS"), ",") {
		origin := strings.TrimRight(strings.TrimSpace(raw), "/")
		if origin == "" {
			continue
		}
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
			errs = append(errs, fmt.Errorf("ALLOWED_ORIGINS has an invalid origin %q", origin))
			continue
		}
		cfg.AllowedOrigins = append(cfg.AllowedOrigins, origin)
	}
	return cfg, errors.Join(errs...)
}

func (c Config) IsProduction() bool { return c.Env == "production" }

func optional(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
