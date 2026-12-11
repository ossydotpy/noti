// the default log level is something other than info
// a valid NOTI_LOG_LEVEL parses to the wrong level
// an invalid NOTI_LOG_LEVEL is accepted by Load

package config

import (
	"log/slog"
	"strings"
	"testing"
)

func loadWithLogLevel(t *testing.T, level string) (Config, error) {
	t.Helper()
	t.Setenv("NOTI_DATABASE_URL", "postgres://noti:noti@127.0.0.1:1/noti?sslmode=disable")
	t.Setenv("NOTI_ENV", "dev")
	t.Setenv("NOTI_SAT_SECRET", "test-sat-secret")
	t.Setenv("NOTI_LOG_LEVEL", level)
	return Load()
}

func TestLoadDefaultsLogLevelToInfo(t *testing.T) {
	cfg, err := loadWithLogLevel(t, "")
	if err != nil {
		t.Fatalf("Load with unset NOTI_LOG_LEVEL: %v", err)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelInfo)
	}
}

func TestLoadParsesLogLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"debug": slog.LevelDebug,
		"info":  slog.LevelInfo,
		"warn":  slog.LevelWarn,
		"error": slog.LevelError,
	}
	for raw, want := range cases {
		cfg, err := loadWithLogLevel(t, raw)
		if err != nil {
			t.Fatalf("Load with NOTI_LOG_LEVEL=%q: %v", raw, err)
		}
		if cfg.LogLevel != want {
			t.Fatalf("LogLevel for %q = %v, want %v", raw, cfg.LogLevel, want)
		}
	}
}

func TestLoadRejectsInvalidLogLevel(t *testing.T) {
	_, err := loadWithLogLevel(t, "verbose")
	if err == nil {
		t.Fatal("Load accepted NOTI_LOG_LEVEL=verbose")
	}
	if !strings.Contains(err.Error(), "NOTI_LOG_LEVEL") {
		t.Fatalf("Load error %q does not name NOTI_LOG_LEVEL", err)
	}
}
