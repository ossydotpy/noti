package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/config"
	"github.com/ossydotpy/noti/server/internal/controlplane"
)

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
	report, err := controlplane.BuildStatus(ctx, pool, projectSlug)
	if err != nil {
		return err
	}
	if err := printStatusReport(cmd, report, jsonOutput); err != nil {
		return err
	}
	if !report.Database.Reachable {
		return errors.New("database unreachable")
	}
	return nil
}

func printStatusReport(cmd *cobra.Command, report controlplane.StatusReport, jsonOutput bool) error {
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

func runDoctor(cmd *cobra.Command, jsonOutput bool) error {
	ctx := cmd.Context()
	databaseURL := os.Getenv("NOTI_DATABASE_URL")
	var pool *pgxpool.Pool
	if databaseURL != "" {
		openedPool, err := openPool(ctx, databaseURL)
		if err == nil {
			pool = openedPool
			defer pool.Close()
		}
	}
	report := controlplane.BuildDoctor(ctx, pool)
	failing := controlplane.CountFailingDoctorChecks(report.Checks)
	if err := printDoctorReport(cmd, report, failing, jsonOutput); err != nil {
		return err
	}
	if failing > 0 {
		return fmt.Errorf("doctor: %d failing check(s)", failing)
	}
	return nil
}

func printDoctorReport(cmd *cobra.Command, report controlplane.DoctorReport, failing int, jsonOutput bool) error {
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
