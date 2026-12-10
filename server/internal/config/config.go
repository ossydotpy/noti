package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL       string
	HTTPAddr          string
	SATSecret         string
	Env               string
	LogLevel          slog.Level
	RateMintPerMin    int
	RateRefreshPerMin int
	RateFeedPerMin    int
	RateSendPerMin    int
	InAppArchiveDays  int
}

func logLevelFromEnv() (slog.Level, error) {
	raw := os.Getenv("NOTI_LOG_LEVEL")
	switch raw {
	case "":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("NOTI_LOG_LEVEL must be one of debug, info, warn, error")
	}
}

func (c Config) IsDev() bool {
	return c.Env == "dev"
}

func DatabaseURL() (string, error) {
	databaseURL := os.Getenv("NOTI_DATABASE_URL")
	if databaseURL == "" {
		return "", fmt.Errorf("NOTI_DATABASE_URL is required")
	}
	return databaseURL, nil
}

func rateLimitFromEnv(name string, fallback int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return parsed, nil
}

type rateEnvValues struct {
	MintPerMin    int
	RefreshPerMin int
	FeedPerMin    int
	SendPerMin    int
	ArchiveDays   int
}

func loadRateEnv() (rateEnvValues, error) {
	mintPerMin, err := rateLimitFromEnv("NOTI_RATE_MINT_PER_MIN", 10)
	if err != nil {
		return rateEnvValues{}, err
	}
	refreshPerMin, err := rateLimitFromEnv("NOTI_RATE_REFRESH_PER_MIN", 30)
	if err != nil {
		return rateEnvValues{}, err
	}
	feedPerMin, err := rateLimitFromEnv("NOTI_RATE_FEED_PER_MIN", 100)
	if err != nil {
		return rateEnvValues{}, err
	}
	sendPerMin, err := rateLimitFromEnv("NOTI_RATE_SEND_PER_MIN", 600)
	if err != nil {
		return rateEnvValues{}, err
	}
	archiveDays, err := rateLimitFromEnv("NOTI_IN_APP_ARCHIVE_DAYS", 30)
	if err != nil {
		return rateEnvValues{}, err
	}
	return rateEnvValues{
		MintPerMin:    mintPerMin,
		RefreshPerMin: refreshPerMin,
		FeedPerMin:    feedPerMin,
		SendPerMin:    sendPerMin,
		ArchiveDays:   archiveDays,
	}, nil
}

func RateEnvError() error {
	_, err := loadRateEnv()
	return err
}

func Load() (Config, error) {
	databaseURL, err := DatabaseURL()
	if err != nil {
		return Config{}, err
	}
	rates, err := loadRateEnv()
	if err != nil {
		return Config{}, err
	}
	logLevel, err := logLevelFromEnv()
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		DatabaseURL:       databaseURL,
		HTTPAddr:          os.Getenv("NOTI_HTTP_ADDR"),
		SATSecret:         os.Getenv("NOTI_SAT_SECRET"),
		Env:               os.Getenv("NOTI_ENV"),
		LogLevel:          logLevel,
		RateMintPerMin:    rates.MintPerMin,
		RateRefreshPerMin: rates.RefreshPerMin,
		RateFeedPerMin:    rates.FeedPerMin,
		RateSendPerMin:    rates.SendPerMin,
		InAppArchiveDays:  rates.ArchiveDays,
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if cfg.Env == "" {
		cfg.Env = "production"
	}
	if cfg.SATSecret == "" && !cfg.IsDev() {
		return Config{}, fmt.Errorf("NOTI_SAT_SECRET is required outside dev")
	}
	return cfg, nil
}
