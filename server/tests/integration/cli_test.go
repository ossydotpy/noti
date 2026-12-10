// serve fails fast when NOTI_DATABASE_URL is unset
// serve fails fast in dev when NOTI_SAT_SECRET is unset
// migrate does not require NOTI_SAT_SECRET outside dev

package integration_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func runServeAndMigrateCLI(t *testing.T) {
	t.Run("serve fails fast when NOTI_DATABASE_URL is unset", func(t *testing.T) {
		binary := buildBinary(t)
		stderr := runBinaryExpectFailure(t, binary, []string{"serve"}, []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			"NOTI_ENV=dev",
		})
		if !strings.Contains(stderr, "NOTI_DATABASE_URL") {
			t.Fatalf("stderr %q does not name NOTI_DATABASE_URL", stderr)
		}
	})

	t.Run("serve fails fast in dev when NOTI_SAT_SECRET is unset", func(t *testing.T) {
		binary := buildBinary(t)
		stderr := runBinaryExpectFailure(t, binary, []string{"serve"}, []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			"NOTI_ENV=dev",
			"NOTI_DATABASE_URL=postgres://noti:noti@127.0.0.1:1/noti?sslmode=disable",
		})
		if !strings.Contains(stderr, "NOTI_SAT_SECRET") {
			t.Fatalf("stderr %q does not name NOTI_SAT_SECRET", stderr)
		}
	})

	t.Run("migrate does not require NOTI_SAT_SECRET outside dev", func(t *testing.T) {
		binary := buildBinary(t)
		stderr := runBinaryExpectFailure(t, binary, []string{"migrate"}, []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			"NOTI_DATABASE_URL=postgres://noti:noti@127.0.0.1:1/noti?sslmode=disable&connect_timeout=2",
		})
		if strings.Contains(stderr, "NOTI_SAT_SECRET") {
			t.Fatalf("migrate stderr %q must not require NOTI_SAT_SECRET", stderr)
		}
	})
}

func runBinaryExpectFailure(t *testing.T, binary string, args []string, env []string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.Stdout = &strings.Builder{}
	err := cmd.Run()
	if err == nil {
		t.Fatalf("noti serve unexpectedly succeeded with env %v", env)
	}
	if ctx.Err() != nil {
		t.Fatalf("noti serve did not exit promptly: %v (stderr %q)", ctx.Err(), stderr.String())
	}
	return stderr.String()
}
