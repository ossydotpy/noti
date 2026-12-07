// status_unknown_project_exits_1_naming_slug_before_output
// status_without_database_url_exits_1_before_output
// status_unreachable_database_exit1_with_json_and_stderr_error
// doctor_all_pass_on_healthy_setup
// doctor_fails_on_broken_secret_ref_without_leaking_secret_values
// doctor_sat_secret_outside_dev_fails_when_unset_and_warns_in_dev_with_exit_0
// doctor_pending_migrations_fail_on_reachable_unmigrated_database

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/store"
)

func runNotiBinary(t *testing.T, binary string, args []string, env []string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = env
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run noti %v: %v (stderr %q)", args, err, stderr.String())
		}
		exitCode = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), exitCode
}

func notiScrubbedEnv(pairs ...string) []string {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	return append(env, pairs...)
}

func assertDoctorCheck(t *testing.T, checks []any, name string) map[string]any {
	t.Helper()
	for _, raw := range checks {
		check := decodeObjectValue(t, raw)
		if check["name"] == name {
			return check
		}
	}
	t.Fatalf("doctor checks %v missing %q", checks, name)
	return nil
}

func TestStatusCommand(t *testing.T) {
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL")
	}
	binary := buildBinary(t)
	testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
	defer cleanupDB()
	if err := migrate.Up(testDBURL); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	env := notiScrubbedEnv("NOTI_DATABASE_URL=" + testDBURL)
	latest, err := migrate.LatestMigrationVersion()
	if err != nil {
		t.Fatalf("latest migration version: %v", err)
	}

	t.Run("status_unknown_project_exits_1_naming_slug_before_output", func(t *testing.T) {
		stdout, stderr, exitCode := runNotiBinary(t, binary, []string{"status", "--json", "--project", "status-ghost"}, env)
		if exitCode != 1 {
			t.Fatalf("status unknown project: got exit %d, want 1 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		if strings.TrimSpace(stdout) != "" {
			t.Fatalf("status unknown project stdout: got %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "status-ghost") {
			t.Fatalf("status unknown project stderr %q does not name status-ghost", stderr)
		}
	})

	t.Run("status_without_database_url_exits_1_before_output", func(t *testing.T) {
		stdout, stderr, exitCode := runNotiBinary(t, binary, []string{"status", "--json"}, notiScrubbedEnv())
		if exitCode != 1 {
			t.Fatalf("status without NOTI_DATABASE_URL: got exit %d, want 1 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		if strings.TrimSpace(stdout) != "" {
			t.Fatalf("status without NOTI_DATABASE_URL stdout: got %q, want empty", stdout)
		}
		if !strings.Contains(stderr, "NOTI_DATABASE_URL") {
			t.Fatalf("status without NOTI_DATABASE_URL stderr %q does not name NOTI_DATABASE_URL", stderr)
		}
	})

	t.Run("status_unreachable_database_exit1_with_json_and_stderr_error", func(t *testing.T) {
		deadEnv := notiScrubbedEnv("NOTI_DATABASE_URL=postgres://noti:noti@127.0.0.1:1/noti?sslmode=disable&connect_timeout=2")
		stdout, stderr, exitCode := runNotiBinary(t, binary, []string{"status", "--json"}, deadEnv)
		if exitCode != 1 {
			t.Fatalf("status unreachable: got exit %d, want 1 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		report := decodeObject(t, []byte(stdout))
		database := decodeObjectValue(t, report["database"])
		if database["reachable"] != false {
			t.Fatalf("unreachable database.reachable: got %v, want false (%s)", database["reachable"], stdout)
		}
		if database["latency_ms"] != float64(0) {
			t.Fatalf("unreachable database.latency_ms: got %v, want 0", database["latency_ms"])
		}
		migrations := decodeObjectValue(t, report["migrations"])
		if migrations["applied"] != float64(0) || migrations["latest"] != float64(latest) || migrations["up_to_date"] != false {
			t.Fatalf("unreachable migrations: got applied %v latest %v up_to_date %v, want applied 0 latest %d up_to_date false", migrations["applied"], migrations["latest"], migrations["up_to_date"], latest)
		}
		if !strings.Contains(stderr, "database unreachable") {
			t.Fatalf("unreachable stderr %q does not contain database unreachable", stderr)
		}
	})
}

func TestDoctorCommand(t *testing.T) {
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL")
	}
	binary := buildBinary(t)

	newMigratedDoctorDB := func(t *testing.T) (*pgxpool.Pool, *store.Queries, string, func()) {
		t.Helper()
		testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
		if err := migrate.Up(testDBURL); err != nil {
			cleanupDB()
			t.Fatalf("apply migrations: %v", err)
		}
		pool := mustPool(t, testDBURL)
		cleanup := func() {
			pool.Close()
			cleanupDB()
		}
		return pool, store.New(pool), testDBURL, cleanup
	}

	t.Run("doctor_all_pass_on_healthy_setup", func(t *testing.T) {
		pool, queries, testDBURL, cleanup := newMigratedDoctorDB(t)
		defer cleanup()
		project, err := queries.CreateProject(context.Background(), store.CreateProjectParams{Name: "Doctor Alpha", Slug: "doctor-alpha"})
		if err != nil {
			t.Fatalf("seed doctor-alpha project: %v", err)
		}
		insertProvider(t, pool, project.ID, "expo", "main", "push", `{}`, `{"api_key":"NOTI_TEST_DOCTOR_SECRET"}`)
		env := notiScrubbedEnv(
			"NOTI_DATABASE_URL="+testDBURL,
			"NOTI_SAT_SECRET=doctor-test-sat-secret",
			"NOTI_TEST_DOCTOR_SECRET=doctor-provider-secret-value",
		)
		stdout, stderr, exitCode := runNotiBinary(t, binary, []string{"doctor", "--json"}, env)
		if exitCode != 0 {
			t.Fatalf("doctor healthy: got exit %d, want 0 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		report := decodeObject(t, []byte(stdout))
		if report["ok"] != true {
			t.Fatalf("doctor healthy ok: got %v, want true (%s)", report["ok"], stdout)
		}
		checks, ok := report["checks"].([]any)
		if !ok {
			t.Fatalf("doctor checks: got %v, want array", report["checks"])
		}
		providerCheck := assertDoctorCheck(t, checks, "provider:doctor-alpha/expo/main")
		if providerCheck["status"] != "pass" {
			t.Fatalf("provider check: got status %v message %v, want pass", providerCheck["status"], providerCheck["message"])
		}
		for _, fixed := range []string{"database-url", "database", "sat-secret", "migrations", "rate-env"} {
			check := assertDoctorCheck(t, checks, fixed)
			if check["status"] != "pass" {
				t.Fatalf("check %s: got status %v message %v, want pass", fixed, check["status"], check["message"])
			}
		}
		if strings.Contains(stdout+stderr, "doctor-provider-secret-value") {
			t.Fatalf("doctor healthy output leaked provider secret value")
		}

	})

	t.Run("doctor_fails_on_broken_secret_ref_without_leaking_secret_values", func(t *testing.T) {
		pool, queries, testDBURL, cleanup := newMigratedDoctorDB(t)
		defer cleanup()
		project, err := queries.CreateProject(context.Background(), store.CreateProjectParams{Name: "Doctor Beta", Slug: "doctor-beta"})
		if err != nil {
			t.Fatalf("seed doctor-beta project: %v", err)
		}
		insertProvider(t, pool, project.ID, "expo", "main", "push", `{}`, `{"api_key":"NOTI_TEST_DOCTOR_MISSING_SECRET"}`)
		env := notiScrubbedEnv(
			"NOTI_DATABASE_URL="+testDBURL,
			"NOTI_SAT_SECRET=doctor-test-sat-secret",
			"NOTI_TEST_DOCTOR_SENTINEL=sentinel-secret-value-must-not-appear",
		)
		stdout, stderr, exitCode := runNotiBinary(t, binary, []string{"doctor", "--json"}, env)
		if exitCode != 1 {
			t.Fatalf("doctor broken secret: got exit %d, want 1 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		report := decodeObject(t, []byte(stdout))
		if report["ok"] != false {
			t.Fatalf("doctor broken secret ok: got %v, want false (%s)", report["ok"], stdout)
		}
		checks, ok := report["checks"].([]any)
		if !ok {
			t.Fatalf("doctor checks: got %v, want array", report["checks"])
		}
		providerCheck := assertDoctorCheck(t, checks, "provider:doctor-beta/expo/main")
		if providerCheck["status"] != "fail" {
			t.Fatalf("broken provider check: got status %v, want fail", providerCheck["status"])
		}
		message, _ := providerCheck["message"].(string)
		if !strings.Contains(message, "NOTI_TEST_DOCTOR_MISSING_SECRET") {
			t.Fatalf("broken provider message %q does not name the missing env var", message)
		}
		if strings.Contains(stdout+stderr, "sentinel-secret-value-must-not-appear") {
			t.Fatalf("doctor broken secret output leaked sentinel secret value (stdout %q stderr %q)", stdout, stderr)
		}
	})

	t.Run("doctor_sat_secret_outside_dev_fails_when_unset_and_warns_in_dev_with_exit_0", func(t *testing.T) {
		_, _, testDBURL, cleanup := newMigratedDoctorDB(t)
		defer cleanup()
		outsideEnv := notiScrubbedEnv("NOTI_DATABASE_URL=" + testDBURL)
		stdout, stderr, exitCode := runNotiBinary(t, binary, []string{"doctor", "--json"}, outsideEnv)
		if exitCode != 1 {
			t.Fatalf("doctor sat-secret outside dev: got exit %d, want 1 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		report := decodeObject(t, []byte(stdout))
		checks, ok := report["checks"].([]any)
		if !ok {
			t.Fatalf("doctor checks: got %v, want array", report["checks"])
		}
		satCheck := assertDoctorCheck(t, checks, "sat-secret")
		if satCheck["status"] != "fail" || satCheck["message"] != "NOTI_SAT_SECRET is not set" {
			t.Fatalf("sat-secret outside dev: got status %v message %v, want fail NOTI_SAT_SECRET is not set", satCheck["status"], satCheck["message"])
		}

		devEnv := notiScrubbedEnv("NOTI_DATABASE_URL="+testDBURL, "NOTI_ENV=dev")
		stdout, stderr, exitCode = runNotiBinary(t, binary, []string{"doctor", "--json"}, devEnv)
		if exitCode != 0 {
			t.Fatalf("doctor sat-secret dev: got exit %d, want 0 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		report = decodeObject(t, []byte(stdout))
		if report["ok"] != true {
			t.Fatalf("doctor sat-secret dev ok: got %v, want true (%s)", report["ok"], stdout)
		}
		checks, ok = report["checks"].([]any)
		if !ok {
			t.Fatalf("doctor checks: got %v, want array", report["checks"])
		}
		satCheck = assertDoctorCheck(t, checks, "sat-secret")
		if satCheck["status"] != "warn" {
			t.Fatalf("sat-secret in dev: got status %v, want warn", satCheck["status"])
		}
	})

	t.Run("doctor_pending_migrations_fail_on_reachable_unmigrated_database", func(t *testing.T) {
		testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
		defer cleanupDB()
		latest, err := migrate.LatestMigrationVersion()
		if err != nil {
			t.Fatalf("latest migration version: %v", err)
		}
		env := notiScrubbedEnv(
			"NOTI_DATABASE_URL="+testDBURL,
			"NOTI_SAT_SECRET=doctor-test-sat-secret",
		)
		stdout, stderr, exitCode := runNotiBinary(t, binary, []string{"doctor", "--json"}, env)
		if exitCode != 1 {
			t.Fatalf("doctor pending migrations: got exit %d, want 1 (stdout %q stderr %q)", exitCode, stdout, stderr)
		}
		report := decodeObject(t, []byte(stdout))
		if report["ok"] != false {
			t.Fatalf("doctor pending migrations ok: got %v, want false (%s)", report["ok"], stdout)
		}
		checks, ok := report["checks"].([]any)
		if !ok {
			t.Fatalf("doctor checks: got %v, want array", report["checks"])
		}
		databaseCheck := assertDoctorCheck(t, checks, "database")
		if databaseCheck["status"] != "pass" {
			t.Fatalf("database check on unmigrated DB: got status %v, want pass", databaseCheck["status"])
		}
		migrationsCheck := assertDoctorCheck(t, checks, "migrations")
		wantMessage := fmt.Sprintf("pending migrations: applied v0, latest v%d", latest)
		if migrationsCheck["status"] != "fail" || migrationsCheck["message"] != wantMessage {
			t.Fatalf("migrations check: got status %v message %v, want fail %q", migrationsCheck["status"], migrationsCheck["message"], wantMessage)
		}
	})
}
