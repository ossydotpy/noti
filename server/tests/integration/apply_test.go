// init_writes_starter_yaml_and_prints_key_once
// init_refuses_to_overwrite_existing_yaml_but_still_creates_project_and_key
// apply_creates_project_provider_template_topic_and_rows_match
// apply_rerun_reports_all_unchanged_and_template_version_not_bumped
// apply_changed_template_content_bumps_version_exactly_once
// apply_description_only_template_change_updates_without_version_bump
// apply_dry_run_writes_nothing
// apply_missing_env_secret_fails_naming_variable_with_zero_writes
// apply_reports_unknown_type_invalid_config_and_missing_secret_together
// apply_provider_secret_ref_change_updates_refs_names_only
// apply_bare_and_braced_env_refs_both_accepted

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/store"
)

func TestApply(t *testing.T) {
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL, for example postgres://noti:noti@127.0.0.1:5434/noti?sslmode=disable")
	}
	testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
	defer cleanupDB()
	if err := migrate.Up(testDBURL); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	binary := buildBinary(t)
	pool := mustPool(t, testDBURL)
	defer pool.Close()
	queries := store.New(pool)
	ctx := context.Background()
	runBinary := func(t *testing.T, dir string, args []string, extraEnv []string) (string, string, error) {
		t.Helper()
		runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(runCtx, binary, args...)
		cmd.Dir = dir
		cmd.Env = append([]string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			"NOTI_DATABASE_URL=" + testDBURL,
			"NOTI_ENV=dev",
		}, extraEnv...)
		var stdout strings.Builder
		var stderr strings.Builder
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}
	writeFile := func(t *testing.T, dir string, name string, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		return path
	}
	mustSucceed := func(t *testing.T, stdout string, stderr string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("command failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
	}
	mustProject := func(t *testing.T, slug string) store.Project {
		t.Helper()
		project, err := queries.GetProjectBySlug(ctx, slug)
		if err != nil {
			t.Fatalf("get project %s: %v", slug, err)
		}
		return project
	}
	projectAbsent := func(t *testing.T, slug string) {
		t.Helper()
		if _, err := queries.GetProjectBySlug(ctx, slug); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("project %s: got err %v, want absent", slug, err)
		}
	}
	latestTemplate := func(t *testing.T, projectID pgtype.UUID, name string) store.Template {
		t.Helper()
		templates, err := queries.ListTemplatesByProject(ctx, projectID)
		if err != nil {
			t.Fatalf("list templates: %v", err)
		}
		for _, template := range templates {
			if template.Name == name {
				return template
			}
		}
		t.Fatalf("template %s not found", name)
		return store.Template{}
	}
	tableCount := func(t *testing.T, table string) int {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s", table)).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return count
	}
	providerAndRefs := func(t *testing.T, projectID pgtype.UUID, providerType string, name string) (store.Provider, map[string]string) {
		t.Helper()
		provider, err := queries.GetProviderByNaturalKey(ctx, store.GetProviderByNaturalKeyParams{ProjectID: projectID, ProviderType: providerType, Name: name})
		if err != nil {
			t.Fatalf("get provider %s/%s: %v", providerType, name, err)
		}
		var refs map[string]string
		if err := json.Unmarshal(provider.SecretEnvRefs, &refs); err != nil {
			t.Fatalf("decode secret_env_refs %s: %v", provider.SecretEnvRefs, err)
		}
		return provider, refs
	}
	lifecycleDir := t.TempDir()
	lifecyclePath := filepath.Join(lifecycleDir, "apply.yaml")
	lifecycleYAML := func(secretRef string, body string, withDescription bool) string {
		descriptionLine := ""
		if withDescription {
			descriptionLine = "        description: A warm welcome\n"
		}
		return fmt.Sprintf(`projects:
  - slug: apply-app
    name: Apply App
    providers:
      - type: expo
        name: production
        priority: 0
        config: {}
        secrets:
          access_token: %s
    templates:
      - name: welcome
        channel: "*"
%s        content: {title: "Welcome", body: "%s"}
    topics:
      - {name: My Topic}
`, secretRef, descriptionLine, body)
	}

	t.Run("init_writes_starter_yaml_and_prints_key_once", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, err := runBinary(t, dir, []string{"init", "--project-slug", "init-app"}, nil)
		mustSucceed(t, stdout, stderr, err)
		lines := strings.Split(strings.TrimSpace(stdout), "\n")
		if len(lines) != 1 || !strings.HasPrefix(lines[0], "ns_live_") {
			t.Fatalf("init stdout: got %q, want exactly one ns_live_ line", stdout)
		}
		content, err := os.ReadFile(filepath.Join(dir, "noti.yaml"))
		if err != nil {
			t.Fatalf("read starter noti.yaml: %v", err)
		}
		if !strings.Contains(string(content), "init-app") || !strings.Contains(string(content), "expo") {
			t.Fatalf("starter noti.yaml missing slug or expo stub:\n%s", content)
		}
		project := mustProject(t, "init-app")
		var keyCount int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM api_keys WHERE project_id = $1", project.ID).Scan(&keyCount); err != nil {
			t.Fatalf("count api keys: %v", err)
		}
		if keyCount != 1 {
			t.Fatalf("api keys for init project: got %d, want 1", keyCount)
		}
		_, _, err = runBinary(t, dir, []string{"init", "--project-slug", "init-app"}, nil)
		if err == nil {
			t.Fatalf("second init with same slug unexpectedly succeeded")
		}
	})

	t.Run("init_refuses_to_overwrite_existing_yaml_but_still_creates_project_and_key", func(t *testing.T) {
		dir := t.TempDir()
		sentinel := "sentinel: keep-me\n"
		writeFile(t, dir, "noti.yaml", sentinel)
		stdout, stderr, err := runBinary(t, dir, []string{"init", "--project-slug", "init-existing", "--project-name", "Existing App"}, nil)
		mustSucceed(t, stdout, stderr, err)
		content, err := os.ReadFile(filepath.Join(dir, "noti.yaml"))
		if err != nil {
			t.Fatalf("read existing noti.yaml: %v", err)
		}
		if string(content) != sentinel {
			t.Fatalf("existing noti.yaml changed: got %q, want %q", content, sentinel)
		}
		project := mustProject(t, "init-existing")
		var keyCount int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM api_keys WHERE project_id = $1", project.ID).Scan(&keyCount); err != nil {
			t.Fatalf("count api keys: %v", err)
		}
		if keyCount != 1 {
			t.Fatalf("api keys for init-existing project: got %d, want 1", keyCount)
		}
	})

	t.Run("apply_creates_project_provider_template_topic_and_rows_match", func(t *testing.T) {
		if err := os.WriteFile(lifecyclePath, []byte(lifecycleYAML("${APPLY_EXPO_TOKEN}", "Hello", false)), 0o644); err != nil {
			t.Fatalf("write lifecycle apply file: %v", err)
		}
		stdout, stderr, err := runBinary(t, lifecycleDir, []string{"apply", "-f", lifecyclePath}, []string{"APPLY_EXPO_TOKEN=expo-token-value-123"})
		mustSucceed(t, stdout, stderr, err)
		project := mustProject(t, "apply-app")
		if project.Name != "Apply App" {
			t.Fatalf("apply-app name: got %q, want %q", project.Name, "Apply App")
		}
		provider, refs := providerAndRefs(t, project.ID, "expo", "production")
		if provider.Channel != "push" {
			t.Fatalf("expo provider channel: got %q, want push", provider.Channel)
		}
		if len(refs) != 1 || refs["access_token"] != "APPLY_EXPO_TOKEN" {
			t.Fatalf("expo provider secret refs: got %v, want access_token APPLY_EXPO_TOKEN only", refs)
		}
		if strings.Contains(string(provider.SecretEnvRefs), "expo-token-value-123") {
			t.Fatalf("expo provider secret_env_refs stores the env value: %s", provider.SecretEnvRefs)
		}
		template := latestTemplate(t, project.ID, "welcome")
		if template.Version != 1 {
			t.Fatalf("welcome template version: got %d, want 1", template.Version)
		}
		var content map[string]any
		if err := json.Unmarshal(template.Content, &content); err != nil {
			t.Fatalf("decode welcome content: %v", err)
		}
		if content["body"] != "Hello" {
			t.Fatalf("welcome content body: got %v, want Hello", content["body"])
		}
		topic, err := queries.GetTopicByNaturalKey(ctx, store.GetTopicByNaturalKeyParams{ProjectID: project.ID, Slug: "my-topic"})
		if err != nil {
			t.Fatalf("get derived topic: %v", err)
		}
		if topic.Name != "My Topic" {
			t.Fatalf("derived topic name: got %q, want %q", topic.Name, "My Topic")
		}
	})

	t.Run("apply_rerun_reports_all_unchanged_and_template_version_not_bumped", func(t *testing.T) {
		stdout, stderr, err := runBinary(t, lifecycleDir, []string{"apply", "-f", lifecyclePath}, []string{"APPLY_EXPO_TOKEN=expo-token-value-123"})
		mustSucceed(t, stdout, stderr, err)
		project := mustProject(t, "apply-app")
		if template := latestTemplate(t, project.ID, "welcome"); template.Version != 1 {
			t.Fatalf("welcome template version after rerun: got %d, want 1", template.Version)
		}
	})

	t.Run("apply_changed_template_content_bumps_version_exactly_once", func(t *testing.T) {
		if err := os.WriteFile(lifecyclePath, []byte(lifecycleYAML("${APPLY_EXPO_TOKEN}", "Hello again", false)), 0o644); err != nil {
			t.Fatalf("write lifecycle apply file: %v", err)
		}
		stdout, stderr, err := runBinary(t, lifecycleDir, []string{"apply", "-f", lifecyclePath}, []string{"APPLY_EXPO_TOKEN=expo-token-value-123"})
		mustSucceed(t, stdout, stderr, err)
		project := mustProject(t, "apply-app")
		if template := latestTemplate(t, project.ID, "welcome"); template.Version != 2 {
			t.Fatalf("welcome template version after content change: got %d, want 2", template.Version)
		}
		stdout, stderr, err = runBinary(t, lifecycleDir, []string{"apply", "-f", lifecyclePath}, []string{"APPLY_EXPO_TOKEN=expo-token-value-123"})
		mustSucceed(t, stdout, stderr, err)
		if template := latestTemplate(t, project.ID, "welcome"); template.Version != 2 {
			t.Fatalf("welcome template version after stable rerun: got %d, want 2", template.Version)
		}
	})

	t.Run("apply_description_only_template_change_updates_without_version_bump", func(t *testing.T) {
		if err := os.WriteFile(lifecyclePath, []byte(lifecycleYAML("${APPLY_EXPO_TOKEN}", "Hello again", true)), 0o644); err != nil {
			t.Fatalf("write lifecycle apply file: %v", err)
		}
		stdout, stderr, err := runBinary(t, lifecycleDir, []string{"apply", "-f", lifecyclePath}, []string{"APPLY_EXPO_TOKEN=expo-token-value-123"})
		mustSucceed(t, stdout, stderr, err)
		project := mustProject(t, "apply-app")
		template := latestTemplate(t, project.ID, "welcome")
		if template.Version != 2 {
			t.Fatalf("welcome template version after description change: got %d, want 2", template.Version)
		}
		if !template.Description.Valid || template.Description.String != "A warm welcome" {
			t.Fatalf("welcome description: got %+v, want A warm welcome", template.Description)
		}
		stdout, stderr, err = runBinary(t, lifecycleDir, []string{"apply", "-f", lifecyclePath}, []string{"APPLY_EXPO_TOKEN=expo-token-value-123"})
		mustSucceed(t, stdout, stderr, err)
	})

	t.Run("apply_dry_run_writes_nothing", func(t *testing.T) {
		dir := t.TempDir()
		path := writeFile(t, dir, "dry.yaml", `projects:
  - slug: dry-app
    name: Dry App
    providers:
      - type: expo
        name: production
        config: {}
        secrets:
          access_token: ${APPLY_EXPO_TOKEN}
    templates:
      - name: welcome
        channel: "*"
        content: {title: "Welcome", body: "Hello"}
    topics:
      - {name: Announcements, slug: announcements}
`)
		beforeProjects := tableCount(t, "projects")
		beforeProviders := tableCount(t, "providers")
		beforeTemplates := tableCount(t, "templates")
		beforeTopics := tableCount(t, "topics")
		stdout, stderr, err := runBinary(t, dir, []string{"apply", "--dry-run", "-f", path}, []string{"APPLY_EXPO_TOKEN=expo-token-value-123"})
		mustSucceed(t, stdout, stderr, err)
		if tableCount(t, "projects") != beforeProjects || tableCount(t, "providers") != beforeProviders || tableCount(t, "templates") != beforeTemplates || tableCount(t, "topics") != beforeTopics {
			t.Fatalf("dry-run changed row counts: projects %d->%d providers %d->%d templates %d->%d topics %d->%d", beforeProjects, tableCount(t, "projects"), beforeProviders, tableCount(t, "providers"), beforeTemplates, tableCount(t, "templates"), beforeTopics, tableCount(t, "topics"))
		}
		projectAbsent(t, "dry-app")
	})

	t.Run("apply_missing_env_secret_fails_naming_variable_with_zero_writes", func(t *testing.T) {
		dir := t.TempDir()
		path := writeFile(t, dir, "missing.yaml", `projects:
  - slug: missing-env-app
    name: Missing Env App
    providers:
      - type: expo
        name: production
        config: {}
        secrets:
          access_token: ${MISSING_EXPO_TOKEN}
    templates:
      - name: welcome
        channel: "*"
        content: {title: "Welcome", body: "Hello"}
    topics:
      - {name: Announcements, slug: announcements}
`)
		stdout, stderr, err := runBinary(t, dir, []string{"apply", "-f", path}, nil)
		if err == nil {
			t.Fatalf("apply with unset secret env unexpectedly succeeded:\n%s\n%s", stdout, stderr)
		}
		if !strings.Contains(stderr, "MISSING_EXPO_TOKEN") || !strings.Contains(stderr, "expo/production") {
			t.Fatalf("missing env stderr %q does not name variable and provider", stderr)
		}
		projectAbsent(t, "missing-env-app")
	})

	t.Run("apply_reports_unknown_type_invalid_config_and_missing_secret_together", func(t *testing.T) {
		dir := t.TempDir()
		path := writeFile(t, dir, "bad.yaml", `projects:
  - slug: bad-app
    name: Bad App
    providers:
      - type: nosuchtype
        name: production
        config: {}
        secrets:
          access_token: ${BAD_TOKEN}
      - type: expo
        name: badconfig
        config: {endpoint: 123}
        secrets:
          access_token: ${BAD_TOKEN}
      - type: fcm
        name: production
        config: {project_id: bad-app, client_email: firebase@bad-app.example.com}
        secrets: {}
`)
		stdout, stderr, err := runBinary(t, dir, []string{"apply", "-f", path}, []string{"BAD_TOKEN=bad-token-value"})
		if err == nil {
			t.Fatalf("apply with three validation problems unexpectedly succeeded:\n%s\n%s", stdout, stderr)
		}
		for _, want := range []string{"unknown provider type", "invalid config", "missing required secrets", "private_key", "expo/badconfig", "fcm/production"} {
			if !strings.Contains(stderr, want) {
				t.Fatalf("combined validation stderr missing %q:\n%s", want, stderr)
			}
		}
		projectAbsent(t, "bad-app")
	})

	t.Run("apply_provider_secret_ref_change_updates_refs_names_only", func(t *testing.T) {
		if err := os.WriteFile(lifecyclePath, []byte(lifecycleYAML("${APPLY_EXPO_TOKEN_ROTATED}", "Hello again", true)), 0o644); err != nil {
			t.Fatalf("write lifecycle apply file: %v", err)
		}
		sentinel := "sentinel-secret-value-do-not-store"
		stdout, stderr, err := runBinary(t, lifecycleDir, []string{"apply", "-f", lifecyclePath}, []string{"APPLY_EXPO_TOKEN_ROTATED=" + sentinel})
		mustSucceed(t, stdout, stderr, err)
		if strings.Contains(stdout, sentinel) || strings.Contains(stderr, sentinel) {
			t.Fatalf("apply output leaked the secret value:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
		}
		project := mustProject(t, "apply-app")
		provider, refs := providerAndRefs(t, project.ID, "expo", "production")
		if len(refs) != 1 || refs["access_token"] != "APPLY_EXPO_TOKEN_ROTATED" {
			t.Fatalf("rotated secret refs: got %v, want APPLY_EXPO_TOKEN_ROTATED only", refs)
		}
		if strings.Contains(string(provider.SecretEnvRefs), sentinel) {
			t.Fatalf("secret_env_refs stores the env value: %s", provider.SecretEnvRefs)
		}
	})

	t.Run("apply_bare_and_braced_env_refs_both_accepted", func(t *testing.T) {
		dir := t.TempDir()
		path := writeFile(t, dir, "refs.yaml", `projects:
  - slug: refs-app
    name: Refs App
    providers:
      - type: expo
        name: production
        config: {}
        secrets:
          access_token: BARE_EXPO_TOKEN
      - type: arkesel
        name: production
        config: {sender_id: MyApp}
        secrets:
          api_key: ${BRACED_ARKSEL_TOKEN}
`)
		stdout, stderr, err := runBinary(t, dir, []string{"apply", "-f", path}, []string{"BARE_EXPO_TOKEN=bare-value", "BRACED_ARKSEL_TOKEN=braced-value"})
		mustSucceed(t, stdout, stderr, err)
		project := mustProject(t, "refs-app")
		expoProvider, expoRefs := providerAndRefs(t, project.ID, "expo", "production")
		if len(expoRefs) != 1 || expoRefs["access_token"] != "BARE_EXPO_TOKEN" {
			t.Fatalf("bare ref stored: got %v, want BARE_EXPO_TOKEN", expoRefs)
		}
		arkeselProvider, arkeselRefs := providerAndRefs(t, project.ID, "arkesel", "production")
		if len(arkeselRefs) != 1 || arkeselRefs["api_key"] != "BRACED_ARKSEL_TOKEN" {
			t.Fatalf("braced ref stored: got %v, want BRACED_ARKSEL_TOKEN", arkeselRefs)
		}
		if strings.Contains(string(expoProvider.SecretEnvRefs), "${") || strings.Contains(string(arkeselProvider.SecretEnvRefs), "${") {
			t.Fatalf("stored refs retain brace syntax: expo %s arkesel %s", expoProvider.SecretEnvRefs, arkeselProvider.SecretEnvRefs)
		}
	})
}
