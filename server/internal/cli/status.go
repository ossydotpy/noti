package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/config"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type statusDatabaseReport struct {
	Reachable bool  `json:"reachable"`
	LatencyMs int64 `json:"latency_ms"`
}

type statusMigrationsReport struct {
	Applied  int  `json:"applied"`
	Latest   int  `json:"latest"`
	UpToDate bool `json:"up_to_date"`
}

type statusAPIKeysReport struct {
	Live    int32 `json:"live"`
	Revoked int32 `json:"revoked"`
}

type statusNotificationsReport struct {
	Scheduled  int32 `json:"scheduled"`
	Pending    int32 `json:"pending"`
	Processing int32 `json:"processing"`
}

type statusReport struct {
	Database         statusDatabaseReport      `json:"database"`
	Migrations       statusMigrationsReport    `json:"migrations"`
	Project          *string                   `json:"project"`
	Projects         int32                     `json:"projects"`
	APIKeys          statusAPIKeysReport       `json:"api_keys"`
	Subscribers      int32                     `json:"subscribers"`
	Notifications    statusNotificationsReport `json:"notifications"`
	DeliveriesFailed int32                     `json:"deliveries_failed"`
}

func NewStatusCmd() *cobra.Command {
	var projectSlug string
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Report database reachability, migration state, and entity counts",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatus(cmd, projectSlug, jsonOutput)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Scope counts to the project with this slug")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Print the report as JSON")
	return cmd
}

func pingDatabase(ctx context.Context, pool *pgxpool.Pool) (bool, int64) {
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	started := time.Now()
	if err := pool.Ping(pingCtx); err != nil {
		return false, 0
	}
	return true, time.Since(started).Milliseconds()
}

func runStatus(cmd *cobra.Command, projectSlug string, jsonOutput bool) error {
	databaseURL, err := config.DatabaseURL()
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	pool, err := openPool(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	latest, _ := migrate.LatestMigrationVersion()
	reachable, latencyMs := pingDatabase(ctx, pool)
	report := statusReport{
		Database: statusDatabaseReport{Reachable: reachable, LatencyMs: latencyMs},
		Migrations: statusMigrationsReport{
			Applied:  0,
			Latest:   latest,
			UpToDate: false,
		},
	}
	if projectSlug != "" {
		report.Project = &projectSlug
	}

	if reachable {
		queries := store.New(pool)
		scope := pgtype.UUID{}
		if projectSlug != "" {
			project, err := queries.GetProjectBySlug(ctx, projectSlug)
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("project %q not found", projectSlug)
			}
			if err != nil {
				return fmt.Errorf("resolve project %q: %w", projectSlug, err)
			}
			scope = project.ID
		}
		applied, err := migrate.AppliedMigrationVersion(ctx, pool)
		if err != nil {
			return err
		}
		report.Migrations.Applied = applied
		report.Migrations.UpToDate = applied >= latest

		projects, err := queries.CountProjects(ctx)
		if err != nil {
			return fmt.Errorf("count projects: %w", err)
		}
		report.Projects = projects
		live, err := queries.CountAPIKeysLive(ctx, scope)
		if err != nil {
			return fmt.Errorf("count live API keys: %w", err)
		}
		report.APIKeys.Live = live
		revoked, err := queries.CountAPIKeysRevoked(ctx, scope)
		if err != nil {
			return fmt.Errorf("count revoked API keys: %w", err)
		}
		report.APIKeys.Revoked = revoked
		subscribers, err := queries.CountSubscribersByProject(ctx, scope)
		if err != nil {
			return fmt.Errorf("count subscribers: %w", err)
		}
		report.Subscribers = subscribers
		statusCounts, err := queries.NotificationStatusCounts(ctx, scope)
		if err != nil {
			return fmt.Errorf("count notifications by status: %w", err)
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
			return fmt.Errorf("count failed deliveries: %w", err)
		}
		report.DeliveriesFailed = failedDeliveries
	}

	if err := printStatusReport(cmd, report, jsonOutput); err != nil {
		return err
	}
	if !reachable {
		return errors.New("database unreachable")
	}
	return nil
}

func printStatusReport(cmd *cobra.Command, report statusReport, jsonOutput bool) error {
	out := cmd.OutOrStdout()
	if jsonOutput {
		encoded, err := json.Marshal(report)
		if err != nil {
			return fmt.Errorf("encode status report: %w", err)
		}
		fmt.Fprintln(out, string(encoded))
		return nil
	}
	if report.Project != nil {
		fmt.Fprintf(out, "project: %s\n", *report.Project)
	}
	if report.Database.Reachable {
		fmt.Fprintf(out, "database: reachable (%dms)\n", report.Database.LatencyMs)
	} else {
		fmt.Fprintln(out, "database: unreachable")
	}
	migrationState := "PENDING"
	if report.Migrations.UpToDate {
		migrationState = "up to date"
	}
	fmt.Fprintf(out, "migrations: applied %d, latest %d (%s)\n", report.Migrations.Applied, report.Migrations.Latest, migrationState)
	fmt.Fprintf(out, "projects: %d\n", report.Projects)
	fmt.Fprintf(out, "api keys: %d live, %d revoked\n", report.APIKeys.Live, report.APIKeys.Revoked)
	fmt.Fprintf(out, "subscribers: %d\n", report.Subscribers)
	fmt.Fprintf(out, "notifications: scheduled=%d pending=%d processing=%d\n", report.Notifications.Scheduled, report.Notifications.Pending, report.Notifications.Processing)
	fmt.Fprintf(out, "deliveries failed: %d\n", report.DeliveriesFailed)
	return nil
}

const (
	doctorCheckPass = "pass"
	doctorCheckWarn = "warn"
	doctorCheckFail = "fail"
)

type doctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type doctorReport struct {
	Checks []doctorCheck `json:"checks"`
	OK     bool          `json:"ok"`
}

func NewDoctorCmd() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check configuration, database reachability, migrations, and provider secrets",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDoctor(cmd, jsonOutput)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Print the report as JSON")
	return cmd
}

func failingDoctorChecks(checks []doctorCheck) int {
	failing := 0
	for _, check := range checks {
		if check.Status == doctorCheckFail {
			failing++
		}
	}
	return failing
}

func runDoctor(cmd *cobra.Command, jsonOutput bool) error {
	ctx := cmd.Context()
	checks := make([]doctorCheck, 0)

	databaseURL := os.Getenv("NOTI_DATABASE_URL")
	urlSet := databaseURL != ""
	if urlSet {
		checks = append(checks, doctorCheck{Name: "database-url", Status: doctorCheckPass, Message: "NOTI_DATABASE_URL is set"})
	} else {
		checks = append(checks, doctorCheck{Name: "database-url", Status: doctorCheckFail, Message: "NOTI_DATABASE_URL is not set"})
	}

	var pool *pgxpool.Pool
	reachable := false
	if urlSet {
		openedPool, err := openPool(ctx, databaseURL)
		if err == nil {
			pool = openedPool
			defer pool.Close()
			var latencyMs int64
			reachable, latencyMs = pingDatabase(ctx, pool)
			if reachable {
				checks = append(checks, doctorCheck{Name: "database", Status: doctorCheckPass, Message: fmt.Sprintf("reachable in %dms", latencyMs)})
			} else {
				checks = append(checks, doctorCheck{Name: "database", Status: doctorCheckFail, Message: "database unreachable"})
			}
		} else {
			checks = append(checks, doctorCheck{Name: "database", Status: doctorCheckFail, Message: "database unreachable"})
		}
	} else {
		checks = append(checks, doctorCheck{Name: "database", Status: doctorCheckFail, Message: "not checked (NOTI_DATABASE_URL unset)"})
	}

	satSecretSet := os.Getenv("NOTI_SAT_SECRET") != ""
	if satSecretSet {
		checks = append(checks, doctorCheck{Name: "sat-secret", Status: doctorCheckPass, Message: "NOTI_SAT_SECRET is set"})
	} else if os.Getenv("NOTI_ENV") == "dev" {
		checks = append(checks, doctorCheck{Name: "sat-secret", Status: doctorCheckWarn, Message: "NOTI_SAT_SECRET is not set (development mode)"})
	} else {
		checks = append(checks, doctorCheck{Name: "sat-secret", Status: doctorCheckFail, Message: "NOTI_SAT_SECRET is not set"})
	}

	latest, latestErr := migrate.LatestMigrationVersion()
	if !reachable {
		checks = append(checks, doctorCheck{Name: "migrations", Status: doctorCheckFail, Message: "not checked (database unreachable)"})
	} else if latestErr != nil {
		checks = append(checks, doctorCheck{Name: "migrations", Status: doctorCheckFail, Message: "could not determine migration versions"})
	} else {
		applied, err := migrate.AppliedMigrationVersion(ctx, pool)
		if err != nil {
			checks = append(checks, doctorCheck{Name: "migrations", Status: doctorCheckFail, Message: "could not determine migration versions"})
		} else if applied >= latest {
			checks = append(checks, doctorCheck{Name: "migrations", Status: doctorCheckPass, Message: fmt.Sprintf("up to date (v%d)", applied)})
		} else {
			checks = append(checks, doctorCheck{Name: "migrations", Status: doctorCheckFail, Message: fmt.Sprintf("pending migrations: applied v%d, latest v%d", applied, latest)})
		}
	}

	if err := config.RateEnvError(); err != nil {
		checks = append(checks, doctorCheck{Name: "rate-env", Status: doctorCheckFail, Message: err.Error()})
	} else {
		checks = append(checks, doctorCheck{Name: "rate-env", Status: doctorCheckPass, Message: "rate-limit variables valid"})
	}

	if !reachable {
		checks = append(checks, doctorCheck{Name: "providers", Status: doctorCheckFail, Message: "not checked (database unreachable)"})
	} else {
		checks = append(checks, doctorProviderChecks(ctx, pool)...)
	}

	failing := failingDoctorChecks(checks)
	report := doctorReport{Checks: checks, OK: failing == 0}
	if err := printDoctorReport(cmd, report, failing, jsonOutput); err != nil {
		return err
	}
	if failing > 0 {
		return fmt.Errorf("doctor: %d failing check(s)", failing)
	}
	return nil
}

func doctorProviderChecks(ctx context.Context, pool *pgxpool.Pool) []doctorCheck {
	queries := store.New(pool)
	registry := providers.Bundled()
	projects, err := queries.ListProjects(ctx)
	if err != nil {
		return []doctorCheck{{Name: "providers", Status: doctorCheckFail, Message: "could not list providers"}}
	}
	checks := make([]doctorCheck, 0)
	for _, project := range projects {
		projectProviders, err := queries.ListProvidersByProject(ctx, project.ID)
		if err != nil {
			return []doctorCheck{{Name: "providers", Status: doctorCheckFail, Message: "could not list providers"}}
		}
		for _, providerRow := range projectProviders {
			name := fmt.Sprintf("provider:%s/%s/%s", project.Slug, providerRow.ProviderType, providerRow.Name)
			if _, ok := registry.Get(providerRow.ProviderType); !ok {
				checks = append(checks, doctorCheck{Name: name, Status: doctorCheckFail, Message: "unknown provider type"})
				continue
			}
			if err := registry.ValidateConfig(providerRow.ProviderType, json.RawMessage(providerRow.Config)); err != nil {
				checks = append(checks, doctorCheck{Name: name, Status: doctorCheckFail, Message: err.Error()})
				continue
			}
			if _, err := providers.ResolveSecrets(json.RawMessage(providerRow.SecretEnvRefs)); err != nil {
				checks = append(checks, doctorCheck{Name: name, Status: doctorCheckFail, Message: err.Error()})
				continue
			}
			checks = append(checks, doctorCheck{Name: name, Status: doctorCheckPass, Message: "config valid, secrets resolvable"})
		}
	}
	return checks
}

func printDoctorReport(cmd *cobra.Command, report doctorReport, failing int, jsonOutput bool) error {
	out := cmd.OutOrStdout()
	if jsonOutput {
		encoded, err := json.Marshal(report)
		if err != nil {
			return fmt.Errorf("encode doctor report: %w", err)
		}
		fmt.Fprintln(out, string(encoded))
		return nil
	}
	for _, check := range report.Checks {
		fmt.Fprintf(out, "%s %s: %s\n", strings.ToUpper(check.Status), check.Name, check.Message)
	}
	if failing == 0 {
		fmt.Fprintln(out, "doctor: ok")
	} else {
		fmt.Fprintf(out, "doctor: %d failing check(s)\n", failing)
	}
	return nil
}
