// feed returns only own non-archived non-expired rows newest first
// feed read filter returns only read or only unread rows
// feed cursor pagination with limit pages without overlap and rejects bad limit and bad cursor with 422
// feed malformed read parameter returns 422 fields.read
// unread-count returns exact count and decreases after mark-read
// mark-read sets read_at and seen_at idempotently preserving first timestamps
// mark-read of another subscriber item or archived item returns 404
// same external_id in two projects: SAT feeds disjoint, cross-project mark-read and topic subscribe return 404

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ossydotpy/noti/server/internal/store"
)

func runFeed(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, queries *store.Queries, keys seededKeys) {
	var feedASAT, feedBSAT string
	t.Run("feed returns only own non-archived non-expired rows newest first", func(t *testing.T) {
		feedAID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-user-a"}`)
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-user-b"}`)
		feedASAT = mintSATFor(t, client, server.URL, keys.valid, "feed-user-a")
		feedBSAT = mintSATFor(t, client, server.URL, keys.valid, "feed-user-b")
		feedBID := ""
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM subscribers WHERE project_id = $1 AND external_id = 'feed-user-b'", keys.projectID).Scan(&feedBID); err != nil {
			t.Fatalf("lookup feed user b: %v", err)
		}
		now := time.Now().UTC()
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-old", now.Add(-30*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-mid", now.Add(-20*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		_, newestNotificationID := insertInAppRow(t, pool, keys.projectID, feedAID, "A-new", now.Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-archived", now.Add(-1*time.Minute), pgtype.Timestamptz{}, nowTS, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-expired", now.Add(-5*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-time.Minute), Valid: true})
		insertInAppRow(t, pool, keys.projectID, feedBID, "B-row", now.Add(-2*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", feedASAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed for user a: got status %d, want 200 (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "A-new,A-mid,A-old" {
			t.Fatalf("feed for user a titles: got %q, want A-new,A-mid,A-old (%s)", joined, body)
		}
		first := decodeObjectValue(t, decodeObject(t, body)["data"].([]any)[0])
		if first["notification"] != newestNotificationID {
			t.Fatalf("feed item notification: got %v, want %s", first["notification"], newestNotificationID)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", feedBSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed for user b: got status %d, want 200 (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "B-row" {
			t.Fatalf("feed for user b titles: got %q, want B-row (%s)", joined, body)
		}
	})

	t.Run("feed read filter returns only read or only unread rows", func(t *testing.T) {
		var feedAID string
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM subscribers WHERE project_id = $1 AND external_id = 'feed-user-a'", keys.projectID).Scan(&feedAID); err != nil {
			t.Fatalf("lookup feed user a: %v", err)
		}
		now := time.Now().UTC()
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-read", now.Add(-15*time.Minute), pgtype.Timestamptz{Time: now.Add(-14 * time.Minute), Valid: true}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?read=true", feedASAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed read=true: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "A-read" {
			t.Fatalf("feed read=true titles: got %q, want A-read (%s)", joined, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?read=false", feedASAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed read=false: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "A-new,A-mid,A-old" {
			t.Fatalf("feed read=false titles: got %q, want A-new,A-mid,A-old (%s)", joined, body)
		}
	})

	t.Run("feed cursor pagination with limit pages without overlap and rejects bad limit and bad cursor with 422", func(t *testing.T) {
		pageUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-page-user"}`)
		pageSAT := mintSATFor(t, client, server.URL, keys.valid, "feed-page-user")
		now := time.Now().UTC()
		insertInAppRow(t, pool, keys.projectID, pageUserID, "page-1", now.Add(-30*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, pageUserID, "page-2", now.Add(-20*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, pageUserID, "page-3", now.Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?limit=2", pageSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed page one: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "page-3,page-2" {
			t.Fatalf("feed page one titles: got %q, want page-3,page-2 (%s)", joined, body)
		}
		cursorValue, ok := decodeObject(t, body)["next_cursor"].(string)
		if !ok || cursorValue == "" {
			t.Fatalf("feed page one next_cursor: got %v, want non-empty string (%s)", decodeObject(t, body)["next_cursor"], body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?limit=2&cursor="+url.QueryEscape(cursorValue), pageSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed page two: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "page-1" {
			t.Fatalf("feed page two titles: got %q, want page-1 (%s)", joined, body)
		}
		if decodeObject(t, body)["next_cursor"] != nil {
			t.Fatalf("feed page two next_cursor: got %v, want null (%s)", decodeObject(t, body)["next_cursor"], body)
		}
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?limit=0", pageSAT, nil, nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("feed bad limit: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["limit"]; !present {
			t.Fatalf("feed bad limit: fields missing limit (%s)", body)
		}
		status, header, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?cursor=not-a-cursor", pageSAT, nil, nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("feed bad cursor: got status %d, want 422 (%s)", status, body)
		}
		fields = problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["cursor"]; !present {
			t.Fatalf("feed bad cursor: fields missing cursor (%s)", body)
		}
	})

	t.Run("feed malformed read parameter returns 422 fields.read", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?read=maybe", feedASAT, nil, nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("feed malformed read: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["read"]; !present {
			t.Fatalf("feed malformed read: fields missing read (%s)", body)
		}
	})

	t.Run("unread-count returns exact count and decreases after mark-read", func(t *testing.T) {
		unreadUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-unread-user"}`)
		unreadSAT := mintSATFor(t, client, server.URL, keys.valid, "feed-unread-user")
		now := time.Now().UTC()
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}
		firstUnreadID, _ := insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-1", now.Add(-30*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-2", now.Add(-20*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-read", now.Add(-15*time.Minute), nowTS, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-archived", now.Add(-10*time.Minute), pgtype.Timestamptz{}, nowTS, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-expired", now.Add(-5*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-time.Minute), Valid: true})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app/unread-count", unreadSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("unread-count: got status %d (%s)", status, body)
		}
		if got := decodeObject(t, body)["count"]; got != float64(2) {
			t.Fatalf("unread-count: got %v, want 2 (%s)", got, body)
		}
		status, _, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+firstUnreadID+"/read", unreadSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("mark-read for unread-count: got status %d (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app/unread-count", unreadSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("unread-count after mark-read: got status %d (%s)", status, body)
		}
		if got := decodeObject(t, body)["count"]; got != float64(1) {
			t.Fatalf("unread-count after mark-read: got %v, want 1 (%s)", got, body)
		}
	})

	var readUserSAT, readUserItemID string
	t.Run("mark-read sets read_at and seen_at idempotently preserving first timestamps", func(t *testing.T) {
		readUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-read-user"}`)
		readUserSAT = mintSATFor(t, client, server.URL, keys.valid, "feed-read-user")
		readUserItemID, _ = insertInAppRow(t, pool, keys.projectID, readUserID, "read-me", time.Now().UTC().Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+readUserItemID+"/read", readUserSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("mark-read: got status %d, want 200 (%s)", status, body)
		}
		first := decodeObject(t, body)
		if first["id"] != readUserItemID || first["read_at"] == nil || first["seen_at"] == nil {
			t.Fatalf("mark-read response mismatch: %s", body)
		}
		status, _, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+readUserItemID+"/read", readUserSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("mark-read repeat: got status %d, want 200 (%s)", status, body)
		}
		second := decodeObject(t, body)
		if second["read_at"] != first["read_at"] || second["seen_at"] != first["seen_at"] {
			t.Fatalf("mark-read repeat changed timestamps: first read_at=%v seen_at=%v, second read_at=%v seen_at=%v", first["read_at"], first["seen_at"], second["read_at"], second["seen_at"])
		}
	})

	t.Run("mark-read of another subscriber item or archived item returns 404", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+readUserItemID+"/read", feedBSAT, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		var readUserID string
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM subscribers WHERE project_id = $1 AND external_id = 'feed-read-user'", keys.projectID).Scan(&readUserID); err != nil {
			t.Fatalf("lookup read user: %v", err)
		}
		archivedID, _ := insertInAppRow(t, pool, keys.projectID, readUserID, "archived-item", time.Now().UTC().Add(-5*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}, pgtype.Timestamptz{})
		status, header, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+archivedID+"/read", readUserSAT, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("same external_id in two projects has disjoint SAT feeds and cross-project actions return 404", func(t *testing.T) {
		projectAID, keyA := seedProjectKey(t, queries, "SAT Alpha", "sat-alpha")
		projectBID, keyB := seedProjectKey(t, queries, "SAT Beta", "sat-beta")
		subAID := createSubscriberViaAPI(t, client, server.URL, keyA, `{"external_id":"twin-user"}`)
		subBID := createSubscriberViaAPI(t, client, server.URL, keyB, `{"external_id":"twin-user"}`)
		itemAID, _ := insertInAppRow(t, pool, projectAID, subAID, "alpha-item", time.Now().UTC().Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		itemBID, _ := insertInAppRow(t, pool, projectBID, subBID, "beta-item", time.Now().UTC().Add(-9*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		satA := mintSATFor(t, client, server.URL, keyA, "twin-user")
		satB := mintSATFor(t, client, server.URL, keyB, "twin-user")
		assertFeedContainsOnly := func(label string, sat string, wantID string, wantTitle string) {
			t.Helper()
			status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", sat, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("%s feed: got status %d (%s)", label, status, body)
			}
			data, ok := decodeObject(t, body)["data"].([]any)
			if !ok || len(data) != 1 {
				t.Fatalf("%s feed: got data %v, want exactly one row (%s)", label, decodeObject(t, body)["data"], body)
			}
			entry := decodeObjectValue(t, data[0])
			if stringField(t, entry, "id") != wantID || stringField(t, entry, "title") != wantTitle {
				t.Fatalf("%s feed row: got id %v title %v, want %s/%s", label, entry["id"], entry["title"], wantID, wantTitle)
			}
		}
		assertFeedContainsOnly("alpha SAT", satA, itemAID, "alpha-item")
		assertFeedContainsOnly("beta SAT", satB, itemBID, "beta-item")
		status, header, body := doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+itemBID+"/read", satA, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		status, header, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+itemAID+"/read", satB, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		insertTopicRow(t, pool, projectBID, "beta-only-topic", "Beta Only", pgtype.Text{})
		status, header, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/beta-only-topic/subscribe", satA, []byte(`{}`), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})
}
