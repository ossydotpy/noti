// readyz returns 503 when the database is unreachable
// protected route rejects a missing Authorization header with 401 problem+json
// protected route rejects malformed credentials (non-Bearer scheme / wrong ns_live_ prefix) with 401
// protected route rejects an unknown API key with 401
// protected route rejects a revoked API key with 401
// protected route rejects an expired API key with 401
// protected route with a valid API key passes auth and reaches the subscriber list handler
// openapi.json returns 200 without auth and contains the registered engine operations
// error envelope is exactly RFC 9457 keys on middleware 401 validation 422 and handler 404
// updated_at trigger advances a past sentinel timestamp on any update

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ossydotpy/noti/server/internal/store"
)

func runHealthAndAuth(t *testing.T, client *http.Client, server *httptest.Server, deadServer *httptest.Server, keys seededKeys, pool *pgxpool.Pool, queries *store.Queries) {
	t.Run("readyz returns 503 when the database is unreachable", func(t *testing.T) {
		resp := get(t, client, deadServer.URL+"/readyz", "")
		defer drain(resp)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("GET /readyz with unreachable DB: got status %d, want 503", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusServiceUnavailable, "not_ready")
	})

	t.Run("protected route rejects a missing Authorization header with 401 problem+json", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "")
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("missing Authorization: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route rejects malformed credentials (non-Bearer scheme / wrong ns_live_ prefix) with 401", func(t *testing.T) {
		for _, header := range []string{"Token " + keys.valid, "Bearer ns_test_" + strings.TrimPrefix(keys.valid, "ns_live_"), "Bearer ", "ns_live_abc"} {
			resp := get(t, client, server.URL+"/api/v1/subscribers", header)
			if resp.StatusCode != http.StatusUnauthorized {
				drain(resp)
				t.Fatalf("malformed Authorization %q: got status %d, want 401", header, resp.StatusCode)
			}
			assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
			drain(resp)
		}
	})

	t.Run("protected route rejects an unknown API key with 401", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "Bearer "+keys.unknown)
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unknown API key: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route rejects a revoked API key with 401", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "Bearer "+keys.revoked)
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("revoked API key: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route rejects an expired API key with 401", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "Bearer "+keys.expired)
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expired API key: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route with a valid API key passes auth and reaches the subscriber list handler", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("valid API key list: got status %d, want 200 (%s)", status, body)
		}
		status, _, body = doRawRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", "bearer "+keys.valid, nil)
		if status != http.StatusOK {
			t.Fatalf("lowercase bearer scheme with valid key: got status %d, want 200 (%s)", status, body)
		}
	})

	t.Run("openapi.json returns 200 without auth and contains the registered engine operations", func(t *testing.T) {
		resp := get(t, client, server.URL+"/openapi.json", "")
		defer drain(resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /openapi.json without auth: got status %d, want 200", resp.StatusCode)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read openapi body: %v", err)
		}
		var spec map[string]any
		if err := json.Unmarshal(body, &spec); err != nil {
			t.Fatalf("openapi body is not JSON: %v (%s)", err, body)
		}
		paths, ok := spec["paths"].(map[string]any)
		if !ok {
			t.Fatalf("openapi spec has no paths object: %s", body)
		}
		for _, path := range []string{"/api/v1/subscribers", "/api/v1/subscribers/{id}", "/api/v1/devices", "/api/v1/devices/{id}", "/api/v1/notifications/send", "/api/v1/notifications/{id}", "/api/v1/topics/{slug}/send", "/api/v1/broadcasts", "/api/v1/broadcasts/{id}", "/api/v1/broadcasts/{id}/cancel"} {
			if _, present := paths[path]; !present {
				t.Fatalf("openapi paths %v does not contain %s", paths, path)
			}
		}
	})

	t.Run("error envelope is exactly RFC 9457 keys on middleware 401 validation 422 and handler 404", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", "", nil, nil)
		assertExactProblemBytes(t, status, header, body, http.StatusUnauthorized, "unauthorized", false)
		status, header, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"email":"x@y.z"}`), nil)
		assertExactProblemBytes(t, status, header, body, http.StatusUnprocessableEntity, "validation_failed", true)
		status, header, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/99999999-9999-9999-9999-999999999999", keys.valid, nil, nil)
		assertExactProblemBytes(t, status, header, body, http.StatusNotFound, "not_found", false)
	})

	t.Run("updated_at trigger advances a past sentinel timestamp on any update", func(t *testing.T) {
		ctx := context.Background()
		project, err := queries.CreateProject(ctx, store.CreateProjectParams{Name: "Trigger Project", Slug: "trigger-project"})
		if err != nil {
			t.Fatalf("seed trigger project: %v", err)
		}
		sentinel := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
		if _, err := pool.Exec(ctx, "INSERT INTO subscribers (project_id, external_id, updated_at) VALUES ($1, $2, $3)", project.ID, "trigger-probe", sentinel); err != nil {
			t.Fatalf("insert subscriber with sentinel updated_at: %v", err)
		}
		var stored time.Time
		if err := pool.QueryRow(ctx, "SELECT updated_at FROM subscribers WHERE project_id = $1 AND external_id = $2", project.ID, "trigger-probe").Scan(&stored); err != nil {
			t.Fatalf("read sentinel updated_at: %v", err)
		}
		if !stored.Equal(sentinel) {
			t.Fatalf("sentinel updated_at: got %v, want %v", stored, sentinel)
		}
		if _, err := pool.Exec(ctx, "UPDATE subscribers SET locale = 'fr-FR' WHERE project_id = $1 AND external_id = $2", project.ID, "trigger-probe"); err != nil {
			t.Fatalf("update subscriber row: %v", err)
		}
		var advanced time.Time
		if err := pool.QueryRow(ctx, "SELECT updated_at FROM subscribers WHERE project_id = $1 AND external_id = $2", project.ID, "trigger-probe").Scan(&advanced); err != nil {
			t.Fatalf("read updated_at after update: %v", err)
		}
		if !advanced.After(sentinel) {
			t.Fatalf("updated_at after update: got %v, want after sentinel %v", advanced, sentinel)
		}
		if advanced.Before(time.Now().Add(-time.Minute)) {
			t.Fatalf("updated_at after update: got %v, want near now", advanced)
		}
	})
}
