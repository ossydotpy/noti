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
	if w.deps.Pool == nil {
		return fmt.Errorf("database pool is not configured")
	}
	tx, err := w.deps.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin dispatch transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := depsQueries(w.deps).WithTx(tx)
	rows, err := queries.ClaimDueScheduledNotifications(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		affected, err := queries.SetNotificationPending(ctx, store.SetNotificationPendingParams{ID: row.ID, ProjectID: row.ProjectID})
		if err != nil {
			return err
		}
		if affected != 1 {
			return fmt.Errorf("claimed scheduled notification %s was not updated", row.ID.String())
		}
		if err := insertJobTx(ctx, tx, ProcessNotificationJobArgs{
			NotificationID: row.ID.String(),
			ProjectID:      row.ProjectID.String(),
		}, &river.InsertOpts{MaxAttempts: 5}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (w *ArchiveExpiredInAppWorker) Work(ctx context.Context, job *river.Job[ArchiveExpiredInAppJobArgs]) error {
	days := w.deps.ArchiveDays
	if days <= 0 {
		days = 30
	}
	_, err := depsQueries(w.deps).ArchiveExpiredInAppNotifications(ctx, int32(days))
	return err
}

func (w *CleanupIdempotencyWorker) Work(ctx context.Context, job *river.Job[CleanupIdempotencyJobArgs]) error {
	_, err := depsQueries(w.deps).DeleteExpiredIdempotencyKeys(ctx)
	return err
}
