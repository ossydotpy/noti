package controlplane

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ossydotpy/noti/server/internal/config"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type StatusDatabaseReport struct {
	Reachable bool  `json:"reachable"`
	LatencyMs int64 `json:"latency_ms"`
}

type StatusMigrationsReport struct {
	Applied  int  `json:"applied"`
	Latest   int  `json:"latest"`
	UpToDate bool `json:"up_to_date"`
}

type StatusAPIKeysReport struct {
	Live    int32 `json:"live"`
	Revoked int32 `json:"revoked"`
}

type StatusNotificationsReport struct {
	Scheduled  int32 `json:"scheduled"`
	Pending    int32 `json:"pending"`
	Processing int32 `json:"processing"`
}

type StatusReport struct {
	Database         StatusDatabaseReport      `json:"database"`
	Migrations       StatusMigrationsReport    `json:"migrations"`
	Project          *string                   `json:"project"`
	Projects         int32                     `json:"projects"`
	APIKeys          StatusAPIKeysReport       `json:"api_keys"`
	Subscribers      int32                     `json:"subscribers"`
	Notifications    StatusNotificationsReport `json:"notifications"`
	DeliveriesFailed int32                     `json:"deliveries_failed"`
}

const (
	DoctorCheckPass = "pass"
	DoctorCheckWarn = "warn"
	DoctorCheckFail = "fail"
)

type DoctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type DoctorReport struct {
	Checks []DoctorCheck `json:"checks"`
	OK     bool          `json:"ok"`
}

func PingDatabase(ctx context.Context, pool *pgxpool.Pool) (bool, int64) {
	if pool == nil {
		return false, 0
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	started := time.Now()
	if err := pool.Ping(pingCtx); err != nil {
		return false, 0
	}
	return true, time.Since(started).Milliseconds()
}

func BuildStatus(ctx context.Context, pool *pgxpool.Pool, projectSlug string) (StatusReport, error) {
	latest, _ := migrate.LatestMigrationVersion()
	reachable, latencyMs := PingDatabase(ctx, pool)
	report := StatusReport{
		Database: StatusDatabaseReport{Reachable: reachable, LatencyMs: latencyMs},
		Migrations: StatusMigrationsReport{
			Applied:  0,
			Latest:   latest,
			UpToDate: false,
		},
	}
	if projectSlug != "" {
		report.Project = &projectSlug
	}
	if !reachable {
		return report, nil
	}
	queries := store.New(pool)
	scope := pgtype.UUID{}
	if projectSlug != "" {
		project, err := queries.GetProjectBySlug(ctx, projectSlug)
		if errors.Is(err, pgx.ErrNoRows) {
			return report, fmt.Errorf("project %q not found", projectSlug)
		}
		if err != nil {
			return report, fmt.Errorf("resolve project %q: %w", projectSlug, err)
		}
		scope = project.ID
	}
	applied, err := migrate.AppliedMigrationVersion(ctx, pool)
	if err != nil {
		return report, err
	}
	report.Migrations.Applied = applied
	report.Migrations.UpToDate = applied >= latest
	projects, err := queries.CountProjects(ctx)
	if err != nil {
		return report, fmt.Errorf("count projects: %w", err)
	}
	report.Projects = projects
	live, err := queries.CountAPIKeysLive(ctx, scope)
	if err != nil {
		return report, fmt.Errorf("count live API keys: %w", err)
	}
	report.APIKeys.Live = live
	revoked, err := queries.CountAPIKeysRevoked(ctx, scope)
	if err != nil {
		return report, fmt.Errorf("count revoked API keys: %w", err)
	}
	report.APIKeys.Revoked = revoked
	subscribers, err := queries.CountSubscribersByProject(ctx, scope)
	if err != nil {
		return report, fmt.Errorf("count subscribers: %w", err)
	}
	report.Subscribers = subscribers
	statusCounts, err := queries.NotificationStatusCounts(ctx, scope)
	if err != nil {
		return report, fmt.Errorf("count notifications by status: %w", err)
	}
	for _, row := range statusCounts {
		switch lifecycle.NotificationStatus(row.Status) {
		case lifecycle.NotificationScheduled:
			report.Notifications.Scheduled = row.Count
		case lifecycle.NotificationPending:
			report.Notifications.Pending = row.Count
		case lifecycle.NotificationProcessing:
			report.Notifications.Processing = row.Count
		}
	}
	failedDeliveries, err := queries.CountFailedDeliveries(ctx, scope)
	if err != nil {
		return report, fmt.Errorf("count failed deliveries: %w", err)
	}
	report.DeliveriesFailed = failedDeliveries
	return report, nil
}

func CountFailingDoctorChecks(checks []DoctorCheck) int {
	failing := 0
	for _, check := range checks {
		if check.Status == DoctorCheckFail {
			failing++
		}
	}
	return failing
}

func BuildDoctor(ctx context.Context, pool *pgxpool.Pool) DoctorReport {
	checks := make([]DoctorCheck, 0)
	databaseURL := os.Getenv("NOTI_DATABASE_URL")
	urlSet := databaseURL != ""
	if urlSet || pool != nil {
		checks = append(checks, DoctorCheck{Name: "database-url", Status: DoctorCheckPass, Message: "NOTI_DATABASE_URL is set"})
	} else {
		checks = append(checks, DoctorCheck{Name: "database-url", Status: DoctorCheckFail, Message: "NOTI_DATABASE_URL is not set"})
	}
	var reachable bool
	var latencyMs int64
	if pool == nil {
		if urlSet {
			checks = append(checks, DoctorCheck{Name: "database", Status: DoctorCheckFail, Message: "database unreachable"})
		} else {
			checks = append(checks, DoctorCheck{Name: "database", Status: DoctorCheckFail, Message: "not checked (NOTI_DATABASE_URL unset)"})
		}
	} else {
		reachable, latencyMs = PingDatabase(ctx, pool)
		if reachable {
			checks = append(checks, DoctorCheck{Name: "database", Status: DoctorCheckPass, Message: fmt.Sprintf("reachable in %dms", latencyMs)})
		} else {
			checks = append(checks, DoctorCheck{Name: "database", Status: DoctorCheckFail, Message: "database unreachable"})
		}
	}
	if os.Getenv("NOTI_SAT_SECRET") != "" {
		checks = append(checks, DoctorCheck{Name: "sat-secret", Status: DoctorCheckPass, Message: "NOTI_SAT_SECRET is set"})
	} else {
		checks = append(checks, DoctorCheck{Name: "sat-secret", Status: DoctorCheckFail, Message: "NOTI_SAT_SECRET is not set"})
	}
	latest, latestErr := migrate.LatestMigrationVersion()
	if !reachable {
		checks = append(checks, DoctorCheck{Name: "migrations", Status: DoctorCheckFail, Message: "not checked (database unreachable)"})
	} else if latestErr != nil {
		checks = append(checks, DoctorCheck{Name: "migrations", Status: DoctorCheckFail, Message: "could not determine migration versions"})
	} else {
		applied, err := migrate.AppliedMigrationVersion(ctx, pool)
		if err != nil {
			checks = append(checks, DoctorCheck{Name: "migrations", Status: DoctorCheckFail, Message: "could not determine migration versions"})
		} else if applied >= latest {
			checks = append(checks, DoctorCheck{Name: "migrations", Status: DoctorCheckPass, Message: fmt.Sprintf("up to date (v%d)", applied)})
		} else {
			checks = append(checks, DoctorCheck{Name: "migrations", Status: DoctorCheckFail, Message: fmt.Sprintf("pending migrations: applied v%d, latest v%d", applied, latest)})
		}
	}
	if err := config.RateEnvError(); err != nil {
		checks = append(checks, DoctorCheck{Name: "rate-env", Status: DoctorCheckFail, Message: err.Error()})
	} else {
		checks = append(checks, DoctorCheck{Name: "rate-env", Status: DoctorCheckPass, Message: "rate-limit variables valid"})
	}
	if !reachable {
		checks = append(checks, DoctorCheck{Name: "providers", Status: DoctorCheckFail, Message: "not checked (database unreachable)"})
	} else {
		checks = append(checks, DoctorProviderChecks(ctx, pool)...)
	}
	failing := CountFailingDoctorChecks(checks)
	return DoctorReport{Checks: checks, OK: failing == 0}
}

func DoctorProviderChecks(ctx context.Context, pool *pgxpool.Pool) []DoctorCheck {
	queries := store.New(pool)
	registry := providers.Bundled()
	projects, err := queries.ListProjects(ctx)
	if err != nil {
		return []DoctorCheck{{Name: "providers", Status: DoctorCheckFail, Message: "could not list providers"}}
	}
	checks := make([]DoctorCheck, 0)
	for _, project := range projects {
		projectProviders, err := queries.ListProvidersByProject(ctx, project.ID)
		if err != nil {
			return []DoctorCheck{{Name: "providers", Status: DoctorCheckFail, Message: "could not list providers"}}
		}
		for _, providerRow := range projectProviders {
			name := fmt.Sprintf("provider:%s/%s/%s", project.Slug, providerRow.ProviderType, providerRow.Name)
			if _, ok := registry.Get(providerRow.ProviderType); !ok {
				checks = append(checks, DoctorCheck{Name: name, Status: DoctorCheckFail, Message: "unknown provider type"})
				continue
			}
			if err := registry.ValidateConfig(providerRow.ProviderType, json.RawMessage(providerRow.Config)); err != nil {
				checks = append(checks, DoctorCheck{Name: name, Status: DoctorCheckFail, Message: err.Error()})
				continue
			}
			if _, err := providers.ResolveSecrets(json.RawMessage(providerRow.SecretEnvRefs)); err != nil {
				checks = append(checks, DoctorCheck{Name: name, Status: DoctorCheckFail, Message: err.Error()})
				continue
			}
			checks = append(checks, DoctorCheck{Name: name, Status: DoctorCheckPass, Message: "config valid, secrets resolvable"})
		}
	}
	return checks
}
