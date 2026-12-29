package config

import (
	"strings"
	"testing"
)

func setValid(t *testing.T) {
	for key, value := range map[string]string{
		"MONGODB_URI": "mongodb://localhost", "REDIS_URL": "redis://localhost",
		"JWT_SECRET": strings.Repeat("a", 32), "VOTER_SECRET": strings.Repeat("b", 32),
		"ALLOWED_ORIGINS": "http://localhost:5173, https://live.example/",
	} {
		t.Setenv(key, value)
	}
}

func TestLoad(t *testing.T) {
	setValid(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AllowedOrigins) != 2 || cfg.AllowedOrigins[1] != "https://live.example" {
		t.Errorf("origins = %v", cfg.AllowedOrigins)
	}
}

func TestLoadRefusesUnsafeSettings(t *testing.T) {
	for key, value := range map[string]string{
		"MONGODB_URI": "", "JWT_SECRET": "short", "VOTER_SECRET": strings.Repeat("a", 32),
		"ALLOWED_ORIGINS": "*", "VOTE_LIMIT_PER_MINUTE": "-1",
	} {
		t.Run(key, func(t *testing.T) {
			setValid(t)
			t.Setenv(key, value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("error = %v, want one naming %s", err, key)
			}
		})
	}
}
