// a request without X-Request-Id receives a missing or malformed response header and the completion log omits request_id or project_id
// a supplied X-Request-Id is replaced instead of echoed in the response header and completion log
// a health probe produces a completion log line
package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/ossydotpy/noti/server/internal/httpapi"
	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func (b *lockedBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buffer.Reset()
}

var mintedRequestID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func TestObservability(t *testing.T) {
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
	projectID, key := seedProjectKey(t, queries, "Observability Project", "observability-project")
	logs := &lockedBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{SkipUnknownJobCheck: true})
	if err != nil {
		t.Fatalf("construct river client: %v", err)
	}
	server := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{
		Pool:        pool,
		Queries:     queries,
		RiverClient: riverClient,
		Registry:    providers.Bundled(),
		SATSecret:   testSATSecret,
		Logger:      logger,
		RateLimits:  httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000},
	}))
	defer server.Close()
	client := &http.Client{Timeout: 10 * time.Second}

	completionLine := func(t *testing.T, requestID string) map[string]any {
		t.Helper()
		for _, raw := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
			if raw == "" {
				continue
			}
			var line map[string]any
			if err := json.Unmarshal([]byte(raw), &line); err != nil {
				t.Fatalf("decode log line %q: %v", raw, err)
			}
			if line["request_id"] == requestID {
				return line
			}
		}
		t.Fatalf("no completion log line with request_id %q in %q", requestID, logs.String())
		return nil
	}

	authedGet := func(t *testing.T, path string, requestID string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		if requestID != "" {
			req.Header.Set("X-Request-Id", requestID)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return resp
	}

	t.Run("a request without X-Request-Id receives a minted response header echoed in the completion log", func(t *testing.T) {
		logs.Reset()
		resp := authedGet(t, "/api/v1/subscribers", "")
		defer drain(resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET subscribers status = %d, want 200", resp.StatusCode)
		}
		requestID := resp.Header.Get("X-Request-Id")
		if !mintedRequestID.MatchString(requestID) {
			t.Fatalf("X-Request-Id = %q, want 32 lowercase hex characters", requestID)
		}
		line := completionLine(t, requestID)
		if line["project_id"] != projectID.String() {
			t.Fatalf("completion log project_id = %v, want %q", line["project_id"], projectID.String())
		}
		if strings.Contains(logs.String(), key) {
			t.Fatalf("completion log leaked the API key: %s", logs.String())
		}
	})

	t.Run("a supplied X-Request-Id is echoed in the response header and completion log", func(t *testing.T) {
		logs.Reset()
		resp := authedGet(t, "/api/v1/subscribers", "client-obs-1")
		defer drain(resp)
		if got := resp.Header.Get("X-Request-Id"); got != "client-obs-1" {
			t.Fatalf("X-Request-Id = %q, want client-obs-1", got)
		}
		if line := completionLine(t, "client-obs-1"); line["path"] != "/api/v1/subscribers" {
			t.Fatalf("completion log path = %v, want /api/v1/subscribers", line["path"])
		}
	})

	t.Run("a health probe produces no completion log line", func(t *testing.T) {
		logs.Reset()
		resp, err := client.Get(server.URL + "/healthz")
		if err != nil {
			t.Fatalf("GET /healthz: %v", err)
		}
		_, _ = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /healthz status = %d, want 200", resp.StatusCode)
		}
		if logs.String() != "" {
			t.Fatalf("health probe produced log output %q, want none", logs.String())
		}
	})
}
