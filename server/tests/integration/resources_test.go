// project_create_and_list_text_and_json
// key_create_list_revoke_flow_never_leaks_raw_or_hash
// key_revoke_missing_and_already_revoked_exit1
// provider_add_validates_and_stores_env_names_only
// provider_list_shows_names_only
// provider_test_expo_unsupported_exits1
// template_push_create_no_bump_on_identical_bump_on_change
// topic_create_auto_slug_and_duplicate_fails

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/store"
)

type resourceRunResult struct {
	stdout   string
	stderr   string
	exitCode int
}

func resourceEnv(databaseURL string, extras ...string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"NOTI_DATABASE_URL=" + databaseURL,
		"NOTI_ENV=dev",
	}
	return append(env, extras...)
}

func resourceRunBinary(t *testing.T, binary string, databaseURL string, extras []string, args ...string) resourceRunResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = resourceEnv(databaseURL, extras...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result := resourceRunResult{stdout: stdout.String(), stderr: stderr.String()}
	if err == nil {
		result.exitCode = 0
		return result
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		result.exitCode = exitError.ExitCode()
		return result
	}
	t.Fatalf("run noti %s: %v (stdout %q stderr %q)", strings.Join(args, " "), err, result.stdout, result.stderr)
	return result
}

func resourceRunExpectSuccess(t *testing.T, binary string, databaseURL string, extras []string, args ...string) resourceRunResult {
	t.Helper()
	result := resourceRunBinary(t, binary, databaseURL, extras, args...)
	if result.exitCode != 0 {
		t.Fatalf("noti %s: exit %d, want 0 (stdout %q stderr %q)", strings.Join(args, " "), result.exitCode, result.stdout, result.stderr)
	}
	return result
}

func resourceRunExpectFailure(t *testing.T, binary string, databaseURL string, extras []string, args ...string) resourceRunResult {
	t.Helper()
	result := resourceRunBinary(t, binary, databaseURL, extras, args...)
	if result.exitCode == 0 {
		t.Fatalf("noti %s: exit 0, want failure (stdout %q stderr %q)", strings.Join(args, " "), result.stdout, result.stderr)
	}
	return result
}

func resourceSeedProject(t *testing.T, queries *store.Queries, slug string) store.Project {
	t.Helper()
	project, err := queries.CreateProject(context.Background(), store.CreateProjectParams{Name: slug, Slug: slug})
	if err != nil {
		t.Fatalf("seed project %s: %v", slug, err)
	}
	return project
}

func resourceFreeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for free port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close free port probe: %v", err)
	}
	return addr
}

func resourceStartServe(t *testing.T, binary string, databaseURL string, addr string) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, binary, "serve")
	cmd.Env = resourceEnv(databaseURL, "NOTI_HTTP_ADDR="+addr, "NOTI_SAT_SECRET="+testSATSecret)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start noti serve: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	baseURL := "http://" + addr
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(baseURL + "/healthz")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return baseURL
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("noti serve did not become healthy at %s (stdout %q stderr %q)", baseURL, stdout.String(), stderr.String())
	return ""
}

func resourceParseJSONRows(t *testing.T, output string) []map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal([]byte(output), &rows); err != nil {
		t.Fatalf("parse JSON rows %q: %v", output, err)
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return rows
}

func resourceFindRow(rows []map[string]any, field string, value string) map[string]any {
	for _, row := range rows {
		if row[field] == value {
			return row
		}
	}
	return nil
}

func resourceWriteFile(t *testing.T, dir string, name string, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestResourceCommands(t *testing.T) {
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL, for example postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable")
	}
	testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
	defer cleanupDB()
	if err := migrate.Up(testDBURL); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	pool := mustPool(t, testDBURL)
	defer pool.Close()
	queries := store.New(pool)
	binary := buildBinary(t)

	t.Run("project_create_and_list_text_and_json", func(t *testing.T) {
		empty := resourceRunExpectSuccess(t, binary, testDBURL, nil, "project", "list", "--json")
		if strings.TrimSpace(empty.stdout) != "[]" {
			t.Fatalf("empty project list --json: got %q, want []", empty.stdout)
		}
		created := resourceRunExpectSuccess(t, binary, testDBURL, nil, "project", "create", "--slug", "alpha-app", "--name", "Alpha App")
		if !strings.Contains(created.stdout, "created project alpha-app") {
			t.Fatalf("project create stdout %q does not name the created slug", created.stdout)
		}
		duplicate := resourceRunExpectFailure(t, binary, testDBURL, nil, "project", "create", "--slug", "alpha-app", "--name", "Alpha Again")
		if !strings.Contains(duplicate.stderr, "alpha-app") {
			t.Fatalf("duplicate project stderr %q does not name the slug", duplicate.stderr)
		}
		invalid := resourceRunExpectFailure(t, binary, testDBURL, nil, "project", "create", "--slug", "Bad_Slug!", "--name", "Bad")
		if !strings.Contains(invalid.stderr, "Bad_Slug!") {
			t.Fatalf("invalid slug stderr %q does not name the slug", invalid.stderr)
		}
		listed := resourceRunExpectSuccess(t, binary, testDBURL, nil, "project", "list")
		if !strings.Contains(listed.stdout, "alpha-app") || !strings.Contains(listed.stdout, "Alpha App") || !strings.Contains(listed.stdout, "SLUG") {
			t.Fatalf("project list text %q missing slug, name, or header", listed.stdout)
		}
		jsonResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "project", "list", "--json")
		rows := resourceParseJSONRows(t, jsonResult.stdout)
		row := resourceFindRow(rows, "slug", "alpha-app")
		if row == nil {
			t.Fatalf("project list --json %q missing alpha-app", jsonResult.stdout)
		}
		if row["name"] != "Alpha App" {
			t.Fatalf("project list --json name: got %v, want Alpha App (%q)", row["name"], jsonResult.stdout)
		}
		for _, field := range []string{"id", "created_at", "updated_at"} {
			value, ok := row[field].(string)
			if !ok || value == "" || value == "-" {
				t.Fatalf("project list --json field %q: got %v, want a timestamp or id string", field, row[field])
			}
		}
	})

	t.Run("key_create_list_revoke_flow_never_leaks_raw_or_hash", func(t *testing.T) {
		project := resourceSeedProject(t, queries, "key-project")
		first := resourceRunExpectSuccess(t, binary, testDBURL, nil, "key", "create", "--project", "key-project", "--name", "first")
		lines := strings.Split(strings.TrimSpace(first.stdout), "\n")
		if len(lines) != 1 {
			t.Fatalf("key create stdout %q: got %d lines, want exactly one raw key line", first.stdout, len(lines))
		}
		rawFirst := strings.TrimSpace(lines[0])
		if !strings.HasPrefix(rawFirst, "ns_live_") {
			t.Fatalf("key create stdout %q does not look like a raw ns_live_ key", rawFirst)
		}
		if strings.Contains(first.stderr, rawFirst) {
			t.Fatalf("key create stderr leaks the raw key")
		}
		second := resourceRunExpectSuccess(t, binary, testDBURL, nil, "key", "create", "--project", "key-project", "--name", "second")
		rawSecond := strings.TrimSpace(second.stdout)
		if !strings.HasPrefix(rawSecond, "ns_live_") || rawSecond == rawFirst {
			t.Fatalf("second key create stdout %q is not a distinct raw key", second.stdout)
		}
		storedKeys, err := queries.ListAPIKeysByProject(context.Background(), project.ID)
		if err != nil {
			t.Fatalf("read stored API keys: %v", err)
		}
		if len(storedKeys) != 2 {
			t.Fatalf("stored API keys: got %d, want 2", len(storedKeys))
		}
		hashes := []string{}
		prefixByName := map[string]string{}
		for _, stored := range storedKeys {
			hashes = append(hashes, stored.KeyHash)
			prefixByName[stored.Name] = stored.KeyPrefix
		}
		assertNoLeak := func(label string, output string) {
			t.Helper()
			for _, secret := range append([]string{rawFirst, rawSecond}, hashes...) {
				if secret != "" && strings.Contains(output, secret) {
					t.Fatalf("%s leaks a raw key or stored hash: %q", label, output)
				}
			}
		}
		textList := resourceRunExpectSuccess(t, binary, testDBURL, nil, "key", "list", "--project", "key-project")
		assertNoLeak("key list text", textList.stdout)
		if !strings.Contains(textList.stdout, prefixByName["first"]) || !strings.Contains(textList.stdout, "first") {
			t.Fatalf("key list text %q missing name or prefix", textList.stdout)
		}
		jsonList := resourceRunExpectSuccess(t, binary, testDBURL, nil, "key", "list", "--project", "key-project", "--json")
		assertNoLeak("key list --json", jsonList.stdout)
		if strings.Contains(jsonList.stdout, "key_hash") {
			t.Fatalf("key list --json carries key_hash: %q", jsonList.stdout)
		}
		rows := resourceParseJSONRows(t, jsonList.stdout)
		if len(rows) != 2 {
			t.Fatalf("key list --json rows: got %d, want 2 (%q)", len(rows), jsonList.stdout)
		}
		firstRow := resourceFindRow(rows, "name", "first")
		if firstRow == nil || firstRow["key_prefix"] != prefixByName["first"] {
			t.Fatalf("key list --json first row: got %v, want prefix %q", firstRow, prefixByName["first"])
		}
		for _, field := range []string{"created_at", "expires_at", "revoked_at", "last_used_at"} {
			if _, present := firstRow[field]; !present {
				t.Fatalf("key list --json first row missing %q (%q)", field, jsonList.stdout)
			}
		}
		revoked := resourceRunExpectSuccess(t, binary, testDBURL, nil, "key", "revoke", "--project", "key-project", "--prefix", prefixByName["first"])
		if !strings.Contains(revoked.stdout, "revoked "+prefixByName["first"]) {
			t.Fatalf("key revoke stdout %q does not name the revoked prefix", revoked.stdout)
		}
		assertNoLeak("key revoke stdout", revoked.stdout)
		addr := resourceFreeAddr(t)
		baseURL := resourceStartServe(t, binary, testDBURL, addr)
		client := &http.Client{Timeout: 10 * time.Second}
		statusRevoked, _, _ := doRequest(t, client, http.MethodGet, baseURL+"/api/v1/subscribers", rawFirst, nil, nil)
		if statusRevoked != http.StatusUnauthorized {
			t.Fatalf("revoked key against serve: got status %d, want 401", statusRevoked)
		}
		statusValid, _, body := doRequest(t, client, http.MethodGet, baseURL+"/api/v1/subscribers", rawSecond, nil, nil)
		if statusValid != http.StatusOK {
			t.Fatalf("surviving key against serve: got status %d, want 200 (%s)", statusValid, body)
		}
	})

	t.Run("key_revoke_missing_and_already_revoked_exit1", func(t *testing.T) {
		project := resourceSeedProject(t, queries, "revoke-project")
		created := resourceRunExpectSuccess(t, binary, testDBURL, nil, "key", "create", "--project", "revoke-project", "--name", "revocable")
		rawKey := strings.TrimSpace(created.stdout)
		storedKeys, err := queries.ListAPIKeysByProject(context.Background(), project.ID)
		if err != nil || len(storedKeys) != 1 {
			t.Fatalf("read stored revocable key: len=%d err=%v", len(storedKeys), err)
		}
		prefix := storedKeys[0].KeyPrefix
		if storedKeys[0].KeyHash == rawKey {
			t.Fatalf("stored key equals raw key")
		}
		missing := resourceRunExpectFailure(t, binary, testDBURL, nil, "key", "revoke", "--project", "revoke-project", "--prefix", "ns_live_nope")
		if !strings.Contains(missing.stderr, "ns_live_nope") || !strings.Contains(missing.stderr, "revoke-project") {
			t.Fatalf("revoke missing stderr %q does not name prefix and project", missing.stderr)
		}
		resourceRunExpectSuccess(t, binary, testDBURL, nil, "key", "revoke", "--project", "revoke-project", "--prefix", prefix)
		again := resourceRunExpectFailure(t, binary, testDBURL, nil, "key", "revoke", "--project", "revoke-project", "--prefix", prefix)
		if !strings.Contains(again.stderr, "already revoked") {
			t.Fatalf("second revoke stderr %q does not say already revoked", again.stderr)
		}
		badExpiry := resourceRunExpectFailure(t, binary, testDBURL, nil, "key", "create", "--project", "revoke-project", "--name", "badexpiry", "--expires-in-days", "0")
		if !strings.Contains(badExpiry.stderr, "expires-in-days") {
			t.Fatalf("bad expiry stderr %q does not name expires-in-days", badExpiry.stderr)
		}
	})

	t.Run("provider_add_validates_and_stores_env_names_only", func(t *testing.T) {
		project := resourceSeedProject(t, queries, "provider-project")
		sentinel := "sentinel-expo-token-value"
		withSecret := []string{"EXPO_ACCESS_TOKEN=" + sentinel}
		created := resourceRunExpectSuccess(t, binary, testDBURL, withSecret, "provider", "add", "--project", "provider-project", "--type", "expo", "--name", "production", "--config", "{}", "--secret", "access_token=EXPO_ACCESS_TOKEN")
		if !strings.Contains(created.stdout, "created provider expo/production") {
			t.Fatalf("provider add stdout %q does not name expo/production", created.stdout)
		}
		if strings.Contains(created.stdout, sentinel) || strings.Contains(created.stderr, sentinel) {
			t.Fatalf("provider add output leaks the secret value")
		}
		providerRows, err := queries.ListProvidersByProject(context.Background(), project.ID)
		if err != nil || len(providerRows) != 1 {
			t.Fatalf("read stored providers: rows=%d err=%v", len(providerRows), err)
		}
		refsJSON := string(providerRows[0].SecretEnvRefs)
		if !strings.Contains(refsJSON, "EXPO_ACCESS_TOKEN") || !strings.Contains(refsJSON, "access_token") {
			t.Fatalf("stored secret_env_refs %q does not hold env names only", refsJSON)
		}
		if strings.Contains(refsJSON, sentinel) {
			t.Fatalf("stored secret_env_refs %q leaks the secret value", refsJSON)
		}
		unknownKey := resourceRunExpectFailure(t, binary, testDBURL, withSecret, "provider", "add", "--project", "provider-project", "--type", "expo", "--name", "other", "--secret", "bogus=EXPO_ACCESS_TOKEN")
		if !strings.Contains(unknownKey.stderr, "bogus") || !strings.Contains(unknownKey.stderr, "access_token") {
			t.Fatalf("unknown secret key stderr %q does not name the key and accepted set", unknownKey.stderr)
		}
		missingSecret := resourceRunExpectFailure(t, binary, testDBURL, nil, "provider", "add", "--project", "provider-project", "--type", "expo", "--name", "other2")
		if !strings.Contains(missingSecret.stderr, "access_token") {
			t.Fatalf("missing required secret stderr %q does not name access_token", missingSecret.stderr)
		}
		unsetEnv := resourceRunExpectFailure(t, binary, testDBURL, nil, "provider", "add", "--project", "provider-project", "--type", "expo", "--name", "other3", "--secret", "access_token=EXPO_UNSET_VAR_XYZ")
		if !strings.Contains(unsetEnv.stderr, "EXPO_UNSET_VAR_XYZ") {
			t.Fatalf("unset env var stderr %q does not name the variable", unsetEnv.stderr)
		}
		badConfig := resourceRunExpectFailure(t, binary, testDBURL, withSecret, "provider", "add", "--project", "provider-project", "--type", "expo", "--name", "other4", "--config", `{"endpoint":123}`, "--secret", "access_token=EXPO_ACCESS_TOKEN")
		if !strings.Contains(badConfig.stderr, "expo") {
			t.Fatalf("bad config stderr %q does not name the provider type", badConfig.stderr)
		}
		unknownType := resourceRunExpectFailure(t, binary, testDBURL, nil, "provider", "add", "--project", "provider-project", "--type", "bogus", "--name", "other5")
		if !strings.Contains(unknownType.stderr, "apns") || !strings.Contains(unknownType.stderr, "hubtel") {
			t.Fatalf("unknown type stderr %q does not list valid types", unknownType.stderr)
		}
		duplicate := resourceRunExpectFailure(t, binary, testDBURL, withSecret, "provider", "add", "--project", "provider-project", "--type", "expo", "--name", "production", "--secret", "access_token=EXPO_ACCESS_TOKEN")
		if !strings.Contains(duplicate.stderr, "already exists") || !strings.Contains(duplicate.stderr, "noti apply") {
			t.Fatalf("duplicate provider stderr %q does not point at noti apply", duplicate.stderr)
		}
	})

	t.Run("provider_list_shows_names_only", func(t *testing.T) {
		resourceSeedProject(t, queries, "provider-list-project")
		sentinel := "sentinel-list-token-value"
		withSecret := []string{"EXPO_ACCESS_TOKEN=" + sentinel}
		resourceRunExpectSuccess(t, binary, testDBURL, withSecret, "provider", "add", "--project", "provider-list-project", "--type", "expo", "--name", "production", "--secret", "access_token=EXPO_ACCESS_TOKEN")
		textResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "provider", "list", "--project", "provider-list-project")
		if !strings.Contains(textResult.stdout, "EXPO_ACCESS_TOKEN") || !strings.Contains(textResult.stdout, "access_token=EXPO_ACCESS_TOKEN") {
			t.Fatalf("provider list text %q does not show secret env names", textResult.stdout)
		}
		if strings.Contains(textResult.stdout, sentinel) {
			t.Fatalf("provider list text leaks the secret value: %q", textResult.stdout)
		}
		jsonResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "provider", "list", "--project", "provider-list-project", "--json")
		if strings.Contains(jsonResult.stdout, sentinel) {
			t.Fatalf("provider list --json leaks the secret value: %q", jsonResult.stdout)
		}
		rows := resourceParseJSONRows(t, jsonResult.stdout)
		row := resourceFindRow(rows, "name", "production")
		if row == nil || row["type"] != "expo" {
			t.Fatalf("provider list --json row: got %v, want expo/production", row)
		}
		refs, ok := row["secret_env_refs"].(map[string]any)
		if !ok || refs["access_token"] != "EXPO_ACCESS_TOKEN" {
			t.Fatalf("provider list --json secret_env_refs: got %v, want access_token env name", row["secret_env_refs"])
		}
	})

	t.Run("provider_test_expo_unsupported_exits1", func(t *testing.T) {
		project := resourceSeedProject(t, queries, "provider-test-project")
		insertProvider(t, pool, project.ID, "expo", "production", "push", `{}`, `{"access_token":"EXPO_ACCESS_TOKEN"}`)
		result := resourceRunExpectFailure(t, binary, testDBURL, []string{"EXPO_ACCESS_TOKEN=sentinel-expo-token-value"}, "provider", "test", "--project", "provider-test-project", "--type", "expo", "--name", "production")
		if !strings.Contains(result.stderr, "does not support") {
			t.Fatalf("provider test expo stderr %q does not say testing is unsupported", result.stderr)
		}
		if strings.Contains(result.stderr, "sentinel-expo-token-value") {
			t.Fatalf("provider test stderr leaks the secret value: %q", result.stderr)
		}
	})

	t.Run("template_push_create_no_bump_on_identical_bump_on_change", func(t *testing.T) {
		project := resourceSeedProject(t, queries, "template-project")
		dir := t.TempDir()
		base := "name: welcome\nchannel: \"*\"\ndescription: Welcome message\ncontent:\n  title: \"Hi\"\n  body: \"Hello\"\nvariables:\n  user_name: Grace\n"
		firstPath := resourceWriteFile(t, dir, "welcome.yaml", base)
		created := resourceRunExpectSuccess(t, binary, testDBURL, nil, "template", "push", "--project", "template-project", "--file", firstPath)
		if !strings.Contains(created.stdout, "created template welcome v1") {
			t.Fatalf("template push create stdout %q does not name welcome v1", created.stdout)
		}
		unchanged := resourceRunExpectSuccess(t, binary, testDBURL, nil, "template", "push", "--project", "template-project", "--file", firstPath)
		if !strings.Contains(unchanged.stdout, "template welcome v1 unchanged") {
			t.Fatalf("identical template push stdout %q is not unchanged v1", unchanged.stdout)
		}
		changed := strings.Replace(base, "Hello", "Hello again", 1)
		changedPath := resourceWriteFile(t, dir, "welcome-changed.yaml", changed)
		updated := resourceRunExpectSuccess(t, binary, testDBURL, nil, "template", "push", "--project", "template-project", "--file", changedPath)
		if !strings.Contains(updated.stdout, "updated template welcome v2") {
			t.Fatalf("changed template push stdout %q does not name welcome v2", updated.stdout)
		}
		descriptionOnly := strings.Replace(changed, "Welcome message", "New description", 1)
		descriptionPath := resourceWriteFile(t, dir, "welcome-desc.yaml", descriptionOnly)
		descResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "template", "push", "--project", "template-project", "--file", descriptionPath)
		if !strings.Contains(descResult.stdout, "updated template welcome v2 (description only)") {
			t.Fatalf("description-only push stdout %q does not name v2 description only", descResult.stdout)
		}
		templateRows, err := queries.ListTemplatesByProject(context.Background(), project.ID)
		if err != nil || len(templateRows) != 1 {
			t.Fatalf("read stored templates: rows=%d err=%v", len(templateRows), err)
		}
		if templateRows[0].Version != 2 {
			t.Fatalf("stored template version: got %d, want 2", templateRows[0].Version)
		}
		if !templateRows[0].Description.Valid || templateRows[0].Description.String != "New description" {
			t.Fatalf("stored template description: got %v, want New description", templateRows[0].Description)
		}
		textResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "template", "list", "--project", "template-project")
		if !strings.Contains(textResult.stdout, "welcome") || !strings.Contains(textResult.stdout, "VERSION") {
			t.Fatalf("template list text %q missing welcome or header", textResult.stdout)
		}
		jsonResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "template", "list", "--project", "template-project", "--json")
		rows := resourceParseJSONRows(t, jsonResult.stdout)
		row := resourceFindRow(rows, "name", "welcome")
		if row == nil || row["channel"] != "*" || row["version"] != float64(2) {
			t.Fatalf("template list --json row: got %v, want welcome * version 2", row)
		}
	})

	t.Run("topic_create_auto_slug_and_duplicate_fails", func(t *testing.T) {
		resourceSeedProject(t, queries, "topic-project")
		created := resourceRunExpectSuccess(t, binary, testDBURL, nil, "topic", "create", "--project", "topic-project", "--name", "My Cool Topic!")
		if !strings.Contains(created.stdout, "created topic my-cool-topic") {
			t.Fatalf("topic create stdout %q does not name my-cool-topic", created.stdout)
		}
		duplicate := resourceRunExpectFailure(t, binary, testDBURL, nil, "topic", "create", "--project", "topic-project", "--name", "My Cool Topic!")
		if !strings.Contains(duplicate.stderr, "my-cool-topic") {
			t.Fatalf("duplicate topic stderr %q does not name the slug", duplicate.stderr)
		}
		custom := resourceRunExpectSuccess(t, binary, testDBURL, nil, "topic", "create", "--project", "topic-project", "--name", "Announcements", "--slug", "announcements", "--description", "Product news")
		if !strings.Contains(custom.stdout, "created topic announcements") {
			t.Fatalf("custom topic create stdout %q does not name announcements", custom.stdout)
		}
		textResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "topic", "list", "--project", "topic-project")
		if !strings.Contains(textResult.stdout, "my-cool-topic") || !strings.Contains(textResult.stdout, "SUBSCRIBER_COUNT") {
			t.Fatalf("topic list text %q missing slug or header", textResult.stdout)
		}
		jsonResult := resourceRunExpectSuccess(t, binary, testDBURL, nil, "topic", "list", "--project", "topic-project", "--json")
		rows := resourceParseJSONRows(t, jsonResult.stdout)
		row := resourceFindRow(rows, "slug", "announcements")
		if row == nil || row["description"] != "Product news" || row["subscriber_count"] != float64(0) {
			t.Fatalf("topic list --json row: got %v, want announcements with description and zero subscribers", row)
		}
	})
}
