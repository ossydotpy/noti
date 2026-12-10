package jobs

import (
	"context"
	"fmt"

	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/store"
)

func depsQueries(deps WorkerDeps) *store.Queries {
	if deps.Queries != nil {
		return deps.Queries
	}
	return store.New(deps.Pool)
}

func (w *DispatchScheduledWorker) Work(ctx context.Context, job *river.Job[DispatchScheduledJobArgs]) error {
	dispatched, err := w.dispatch(ctx)
	if err != nil {
		w.deps.logger().ErrorContext(ctx, "dispatch scheduled job failed", "job_kind", job.Kind, "error", err)
		return err
	}
	if dispatched > 0 {
		w.deps.logger().InfoContext(ctx, "scheduled notifications dispatched", "count", dispatched)
	}
	return nil
}

func (w *DispatchScheduledWorker) dispatch(ctx context.Context) (int, error) {
	if w.deps.Pool == nil {
		return 0, fmt.Errorf("database pool is not configured")
	}
	tx, err := w.deps.Pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin dispatch transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := depsQueries(w.deps).WithTx(tx)
	rows, err := queries.ClaimDueScheduledNotifications(ctx)
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		affected, err := queries.SetNotificationPending(ctx, store.SetNotificationPendingParams{ID: row.ID, ProjectID: row.ProjectID})
		if err != nil {
			return 0, err
		}
		if affected != 1 {
			return 0, fmt.Errorf("claimed scheduled notification %s was not updated", row.ID.String())
		}
		if err := insertJobTx(ctx, tx, ProcessNotificationJobArgs{
			NotificationID: row.ID.String(),
			ProjectID:      row.ProjectID.String(),
		}, &river.InsertOpts{MaxAttempts: 5}); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(rows), nil
}

func (w *ArchiveExpiredInAppWorker) Work(ctx context.Context, job *river.Job[ArchiveExpiredInAppJobArgs]) error {
	archived, err := w.archive(ctx)
	if err != nil {
		w.deps.logger().ErrorContext(ctx, "archive expired in-app job failed", "job_kind", job.Kind, "error", err)
		return err
	}
	if archived > 0 {
		w.deps.logger().InfoContext(ctx, "expired in-app notifications archived", "count", archived)
	}
	return nil
}

func (w *ArchiveExpiredInAppWorker) archive(ctx context.Context) (int64, error) {
	days := w.deps.ArchiveDays
	if days <= 0 {
		days = 30
	}
	return depsQueries(w.deps).ArchiveExpiredInAppNotifications(ctx, int32(days))
}

func (w *CleanupIdempotencyWorker) Work(ctx context.Context, job *river.Job[CleanupIdempotencyJobArgs]) error {
	deleted, err := w.cleanup(ctx)
	if err != nil {
		w.deps.logger().ErrorContext(ctx, "cleanup idempotency job failed", "job_kind", job.Kind, "error", err)
		return err
	}
	if deleted > 0 {
		w.deps.logger().InfoContext(ctx, "expired idempotency keys deleted", "count", deleted)
	}
	return nil
}

func (w *CleanupIdempotencyWorker) cleanup(ctx context.Context) (int64, error) {
	return depsQueries(w.deps).DeleteExpiredIdempotencyKeys(ctx)
}
