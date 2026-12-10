// mint rate limit returns 429 too_many_requests with Retry-After after bucket exhausted
// scheduled_dispatch_moves_due_notifications_to_pending_and_enqueues_processing
// scheduled_dispatch_double_run_dispatches_each_notification_exactly_once
// in_app_archiver_archives_expired_and_stale_rows_only
// idempotency_cleanup_deletes_only_expired_keys
// send_rate_limit_returns_429_with_retry_after_after_injected_budget_exhausted

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/httpapi"
	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

func runMaintenanceAndRateLimits(t *testing.T, client *http.Client, pool *pgxpool.Pool, queries *store.Queries, riverClient *river.Client[pgx.Tx], registry *providers.Registry, keys seededKeys) {
	t.Run("mint rate limit returns 429 too_many_requests with Retry-After after bucket exhausted", func(t *testing.T) {
		limitServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: pool, Queries: queries, RiverClient: riverClient, Registry: registry, SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 2, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000}}))
		defer limitServer.Close()
		for attempt := 1; attempt <= 2; attempt++ {
			status, _, body := mintSession(t, client, limitServer.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
			if status != http.StatusCreated {
				t.Fatalf("rate limit mint attempt %d: got status %d, want 201 (%s)", attempt, status, body)
			}
		}
		status, header, body := mintSession(t, client, limitServer.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusTooManyRequests {
			t.Fatalf("rate limit mint attempt 3: got status %d, want 429 (%s)", status, body)
		}
		assertProblemCodeBytes(t, status, header, body, http.StatusTooManyRequests, "too_many_requests")
		retryAfter, err := strconv.Atoi(header.Get("Retry-After"))
		if err != nil || retryAfter < 1 {
			t.Fatalf("rate limit Retry-After: got %q, want integer >= 1", header.Get("Retry-After"))
		}
	})

	t.Run("scheduled_dispatch_moves_due_notifications_to_pending_and_enqueues_processing", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		execServer, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-dispatch-due")
		subscriberID := createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"exec-dispatch-due-user"}`)
		dueID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(-time.Minute))
		futureID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(time.Hour))
		inserted, err := execClient.Insert(context.Background(), jobs.DispatchScheduledJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert dispatch job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, inserted.Job.ID, 30*time.Second)
		pollNotificationStatus(t, queries, projectID, dueID, "completed", 30*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, dueID)
		if len(deliveries) != 1 || deliveries[0].Channel != "in_app" || deliveries[0].Status != "delivered" {
			t.Fatalf("dispatched due deliveries: got %+v, want one delivered in_app", deliveries)
		}
		if got := countRiverJobsForNotification(t, pool, dueID); got != 1 {
			t.Fatalf("process jobs for due notification: got %d, want 1", got)
		}
		future, err := queries.GetNotificationByID(context.Background(), store.GetNotificationByIDParams{ID: mustParseTestUUID(t, futureID), ProjectID: projectID})
		if err != nil {
			t.Fatalf("get future scheduled notification: %v", err)
		}
		if future.Status != "scheduled" {
			t.Fatalf("future notification status: got %q, want scheduled", future.Status)
		}
		if got := countRiverJobsForNotification(t, pool, futureID); got != 0 {
			t.Fatalf("process jobs for future notification: got %d, want 0", got)
		}
	})

	t.Run("scheduled_dispatch_double_run_dispatches_each_notification_exactly_once", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		execServer, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-dispatch-double")
		subscriberID := createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"exec-dispatch-double-user"}`)
		firstID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(-2*time.Minute))
		secondID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(-time.Minute))
		firstInserted, err := execClient.Insert(context.Background(), jobs.DispatchScheduledJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert first dispatch job: %v", err)
		}
		secondInserted, err := execClient.Insert(context.Background(), jobs.DispatchScheduledJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert second dispatch job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, firstInserted.Job.ID, 30*time.Second)
		waitForRiverJobCompleted(t, pool, secondInserted.Job.ID, 30*time.Second)
		pollNotificationStatus(t, queries, projectID, firstID, "completed", 30*time.Second)
		pollNotificationStatus(t, queries, projectID, secondID, "completed", 30*time.Second)
		for _, notificationID := range []string{firstID, secondID} {
			deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
			if len(deliveries) != 1 {
				t.Fatalf("deliveries for %s: got %d, want exactly 1", notificationID, len(deliveries))
			}
			if got := countRiverJobsForNotification(t, pool, notificationID); got != 1 {
				t.Fatalf("process jobs for %s: got %d, want exactly 1", notificationID, got)
			}
		}
	})

	t.Run("in_app_archiver_archives_expired_and_stale_rows_only", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		execServer, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-archiver")
		subscriberID := createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"exec-archiver-user"}`)
		now := time.Now().UTC()
		sentinel := pgtype.Timestamptz{Time: now.Add(-72 * time.Hour).Truncate(time.Second), Valid: true}
		expiredID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-expired", now, pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true})
		staleID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-stale", now.Add(-31*24*time.Hour), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		freshID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-fresh", now, pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		futureExpiryID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-future-expiry", now.Add(-40*24*time.Hour), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(24 * time.Hour), Valid: true})
		alreadyID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-already", now.Add(-40*24*time.Hour), pgtype.Timestamptz{}, sentinel, pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true})
		inserted, err := execClient.Insert(context.Background(), jobs.ArchiveExpiredInAppJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert archive job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, inserted.Job.ID, 30*time.Second)
		readArchivedAt := func(feedID string) pgtype.Timestamptz {
			t.Helper()
			var archivedAt pgtype.Timestamptz
			if err := pool.QueryRow(context.Background(), "SELECT archived_at FROM in_app_notifications WHERE id = $1", mustParseTestUUID(t, feedID)).Scan(&archivedAt); err != nil {
				t.Fatalf("read archived_at for %s: %v", feedID, err)
			}
			return archivedAt
		}
		if !readArchivedAt(expiredID).Valid {
			t.Fatal("expired in-app row was not archived")
		}
		if !readArchivedAt(staleID).Valid {
			t.Fatal("stale in-app row was not archived")
		}
		if readArchivedAt(freshID).Valid {
			t.Fatal("fresh in-app row was archived")
		}
		if readArchivedAt(futureExpiryID).Valid {
			t.Fatal("future-expiry in-app row was archived")
		}
		if got := readArchivedAt(alreadyID); !got.Valid || !got.Time.Equal(sentinel.Time) {
			t.Fatalf("already-archived row timestamp: got %v, want unchanged sentinel %v", got, sentinel.Time)
		}
	})

	t.Run("idempotency_cleanup_deletes_only_expired_keys", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		_, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, _ := seedExecutionProject(t, queries, "exec-idem-cleanup")
		now := time.Now().UTC()
		if _, err := pool.Exec(context.Background(), "INSERT INTO idempotency_keys (project_id, key, request_hash, expires_at) VALUES ($1, 'cleanup-expired', 'hash-expired', $2), ($1, 'cleanup-live', 'hash-live', $3)", projectID, now.Add(-time.Hour), now.Add(time.Hour)); err != nil {
			t.Fatalf("seed idempotency rows: %v", err)
		}
		inserted, err := execClient.Insert(context.Background(), jobs.CleanupIdempotencyJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert cleanup job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, inserted.Job.ID, 30*time.Second)
		var remaining int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM idempotency_keys WHERE project_id = $1 AND key = 'cleanup-expired'", projectID).Scan(&remaining); err != nil {
			t.Fatalf("count expired idempotency rows: %v", err)
		}
		if remaining != 0 {
			t.Fatalf("expired idempotency rows remaining: got %d, want 0", remaining)
		}
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM idempotency_keys WHERE project_id = $1 AND key = 'cleanup-live'", projectID).Scan(&remaining); err != nil {
			t.Fatalf("count live idempotency rows: %v", err)
		}
		if remaining != 1 {
			t.Fatalf("live idempotency rows remaining: got %d, want 1", remaining)
		}
	})

	t.Run("send_rate_limit_returns_429_with_retry_after_after_injected_budget_exhausted", func(t *testing.T) {
		limitServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: pool, Queries: queries, RiverClient: riverClient, Registry: registry, SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 2}}))
		defer limitServer.Close()
		createSubscriberViaAPI(t, client, limitServer.URL, keys.valid, `{"external_id":"send-limit-user"}`)
		for attempt := 1; attempt <= 2; attempt++ {
			payload := fmt.Sprintf(`{"subscriber_external_id":"send-limit-user","channels":["in_app"],"content":{"title":"Limit %d","body":"Body"}}`, attempt)
			status, _, body := doRequest(t, client, http.MethodPost, limitServer.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
			if status != http.StatusAccepted {
				t.Fatalf("send rate limit attempt %d: got status %d, want 202 (%s)", attempt, status, body)
			}
		}
		payload := `{"subscriber_external_id":"send-limit-user","channels":["in_app"],"content":{"title":"Limit 3","body":"Body"}}`
		status, header, body := doRequest(t, client, http.MethodPost, limitServer.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusTooManyRequests, "too_many_requests")
		retryAfter, err := strconv.Atoi(header.Get("Retry-After"))
		if err != nil || retryAfter < 1 {
			t.Fatalf("send rate limit Retry-After: got %q, want integer >= 1", header.Get("Retry-After"))
		}
	})
}
