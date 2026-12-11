// backfill covers more rows than one batch
// broadcast child backfill reuses the broadcast id

package integration_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/ossydotpy/noti/server/internal/migrate"
)

func TestSendingBackfillBatchesAndBroadcastChildren(t *testing.T) {
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL")
	}
	testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
	defer cleanupDB()

	db, err := sql.Open("pgx", testDBURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()
	goose.SetBaseFS(os.DirFS(filepath.Join(serverRoot(t), "internal", "migrate", "migrations")))
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("set goose dialect: %v", err)
	}
	if err := goose.UpTo(db, ".", 10); err != nil {
		t.Fatalf("apply migrations through version 10: %v", err)
	}

	ctx := context.Background()
	var projectID string
	if err := db.QueryRowContext(ctx, `INSERT INTO projects (name, slug) VALUES ('Backfill App', 'backfill-app') RETURNING id`).Scan(&projectID); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	var subscriberID string
	if err := db.QueryRowContext(ctx, `INSERT INTO subscribers (project_id, external_id) VALUES ($1, 'backfill-user') RETURNING id`, projectID).Scan(&subscriberID); err != nil {
		t.Fatalf("seed subscriber: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO notifications (project_id, subscriber_id, channels, data_payload) SELECT $1, $2, '["in_app"]'::jsonb, '{}'::jsonb FROM generate_series(1, 2500)`, projectID, subscriberID); err != nil {
		t.Fatalf("seed notifications: %v", err)
	}
	var broadcastID string
	if err := db.QueryRowContext(ctx, `INSERT INTO broadcasts (project_id, audience_type, channels, data_payload) VALUES ($1, 'all', '["in_app"]'::jsonb, '{}'::jsonb) RETURNING id`, projectID).Scan(&broadcastID); err != nil {
		t.Fatalf("seed broadcast: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO notifications (project_id, subscriber_id, broadcast_id, channels, data_payload) VALUES ($1, $2, $3, '["in_app"]'::jsonb, '{}'::jsonb)`, projectID, subscriberID, broadcastID); err != nil {
		t.Fatalf("seed broadcast notification: %v", err)
	}
	if err := migrate.Up(testDBURL); err != nil {
		t.Fatalf("apply migration 11: %v", err)
	}

	var total, nullCount, mismatch int
	if err := db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE batch_id IS NULL), count(*) FILTER (WHERE batch_id IS DISTINCT FROM COALESCE(broadcast_id, id)) FROM notifications WHERE project_id = $1`, projectID).Scan(&total, &nullCount, &mismatch); err != nil {
		t.Fatalf("count backfilled notifications: %v", err)
	}
	if total != 2501 || nullCount != 0 || mismatch != 0 {
		t.Fatalf("backfill result: total=%d null=%d mismatch=%d, want 2501/0/0", total, nullCount, mismatch)
	}
}
