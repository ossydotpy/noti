package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/store"
)

const broadcastBatchSize = 500

const stuckBroadcastAge = 5 * time.Minute

func (w *BroadcastFanOutWorker) Work(ctx context.Context, job *river.Job[BroadcastFanOutJobArgs]) error {
	err := w.fanOut(ctx, job.Args)
	if err != nil {
		w.deps.logger().ErrorContext(ctx, "broadcast fan-out job failed", "job_kind", job.Kind, "broadcast_id", job.Args.BroadcastID, "project_id", job.Args.ProjectID, "error", err)
	}
	return err
}

func (w *BroadcastFanOutWorker) fanOut(ctx context.Context, args BroadcastFanOutJobArgs) error {
	broadcastID, valid := parseUUIDArg(args.BroadcastID)
	projectID, projectValid := parseUUIDArg(args.ProjectID)
	if !valid || !projectValid {
		return nil
	}
	if w.deps.Pool == nil {
		return fmt.Errorf("database pool is not configured")
	}
	tx, err := w.deps.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin broadcast fanout transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := w.txQueries(tx)
	broadcast, err := queries.GetBroadcastByIDForUpdate(ctx, store.GetBroadcastByIDForUpdateParams{ID: broadcastID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if lifecycle.BroadcastStatus(broadcast.Status).Terminal() {
		return nil
	}
	now := time.Now().UTC()
	if broadcast.ScheduledAt.Valid && broadcast.ScheduledAt.Time.After(now) {
		if err := insertJobTx(ctx, tx, args, &river.InsertOpts{MaxAttempts: 5, ScheduledAt: broadcast.ScheduledAt.Time}); err != nil {
			return fmt.Errorf("reschedule broadcast fanout: %w", err)
		}
		return tx.Commit(ctx)
	}
	channels := decodeChannels(broadcast.Channels)
	audienceCutoff := broadcast.AudienceCutoffAt
	expectedCount := broadcast.ExpectedCount
	if !audienceCutoff.Valid {
		audienceCutoff = pgtype.Timestamptz{Time: now, Valid: true}
		expectedCount, err = countBroadcastRecipients(ctx, queries, broadcast, channels, audienceCutoff)
		if err != nil {
			return err
		}
	}
	recipients, err := listBroadcastRecipients(ctx, queries, broadcast, channels, audienceCutoff)
	if err != nil {
		return w.failBroadcast(ctx, queries, tx, broadcast, expectedCount, audienceCutoff, now, err)
	}
	input, err := broadcastNotificationInput(broadcast)
	if err != nil {
		return w.failBroadcast(ctx, queries, tx, broadcast, expectedCount, audienceCutoff, now, err)
	}
	var createdDelta int32
	for _, recipient := range recipients {
		_, inserted, err := CreateNotificationInTx(ctx, queries, tx, ProcessJobEnqueuerFromContext(), broadcast.ProjectID, recipient, input)
		if err != nil {
			return err
		}
		if inserted {
			createdDelta++
		}
	}
	status := lifecycle.BroadcastFanningOut
	var completedAt pgtype.Timestamptz
	fanOutComplete := lifecycle.FanOutComplete(len(recipients), broadcastBatchSize)
	if fanOutComplete {
		status = lifecycle.BroadcastCompleted
		completedAt = pgtype.Timestamptz{Time: now, Valid: true}
	}
	cursorCreatedAt := broadcast.CursorCreatedAt
	cursorID := broadcast.CursorID
	if len(recipients) > 0 {
		last := recipients[len(recipients)-1]
		cursorCreatedAt = last.CreatedAt
		cursorID = last.ID
	}
	if _, err := queries.UpdateBroadcastProgress(ctx, store.UpdateBroadcastProgressParams{
		Status:           string(status),
		ExpectedCount:    expectedCount,
		CreatedDelta:     createdDelta,
		CursorCreatedAt:  cursorCreatedAt,
		CursorID:         cursorID,
		AudienceCutoffAt: audienceCutoff,
		CompletedAt:      completedAt,
		ID:               broadcast.ID,
		ProjectID:        broadcast.ProjectID,
	}); err != nil {
		return err
	}
	if !fanOutComplete {
		if err := insertJobTx(ctx, tx, args, &river.InsertOpts{MaxAttempts: 5}); err != nil {
			return fmt.Errorf("enqueue next broadcast fanout batch: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.deps.logger().InfoContext(ctx, "broadcast fan-out batch completed", "broadcast_id", broadcast.ID.String(), "project_id", broadcast.ProjectID.String(), "status", string(status), "recipients", len(recipients), "created", createdDelta, "expected", expectedCount)
	return nil
}

func (w *BroadcastFanOutWorker) failBroadcast(ctx context.Context, queries *store.Queries, tx pgx.Tx, broadcast store.Broadcast, expectedCount int32, audienceCutoff pgtype.Timestamptz, now time.Time, cause error) error {
	if _, err := queries.UpdateBroadcastProgress(ctx, store.UpdateBroadcastProgressParams{
		Status:           string(lifecycle.BroadcastFailed),
		ExpectedCount:    expectedCount,
		CreatedDelta:     0,
		CursorCreatedAt:  broadcast.CursorCreatedAt,
		CursorID:         broadcast.CursorID,
		AudienceCutoffAt: audienceCutoff,
		CompletedAt:      pgtype.Timestamptz{Time: now, Valid: true},
		ID:               broadcast.ID,
		ProjectID:        broadcast.ProjectID,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.deps.logger().WarnContext(ctx, "broadcast fan-out failed", "broadcast_id", broadcast.ID.String(), "project_id", broadcast.ProjectID.String(), "expected", expectedCount, "error", cause)
	return nil
}

func (w *BroadcastFanOutWorker) txQueries(tx pgx.Tx) *store.Queries {
	if w.deps.Queries != nil {
		return w.deps.Queries.WithTx(tx)
	}
	return store.New(tx)
}

func (w *BroadcastReaperWorker) Work(ctx context.Context, job *river.Job[BroadcastReaperJobArgs]) error {
	reaped, err := w.reap(ctx)
	if err != nil {
		w.deps.logger().ErrorContext(ctx, "broadcast reap job failed", "job_kind", job.Kind, "error", err)
		return err
	}
	if reaped > 0 {
		w.deps.logger().InfoContext(ctx, "stuck broadcasts reaped", "count", reaped)
	}
	return nil
}

func (w *BroadcastReaperWorker) reap(ctx context.Context) (int, error) {
	if w.deps.Pool == nil {
		return 0, fmt.Errorf("database pool is not configured")
	}
	queries := w.plainQueries()
	stuckBefore := pgtype.Timestamptz{Time: time.Now().UTC().Add(-stuckBroadcastAge), Valid: true}
	candidates, err := queries.ListStuckBroadcasts(ctx, store.ListStuckBroadcastsParams{StuckBefore: stuckBefore, LimitCount: 100})
	if err != nil {
		return 0, err
	}
	for _, candidate := range candidates {
		if err := queries.MarkBroadcastFailed(ctx, store.MarkBroadcastFailedParams{ID: candidate.ID, ProjectID: candidate.ProjectID}); err != nil {
			return 0, err
		}
	}
	return len(candidates), nil
}

func (w *BroadcastReaperWorker) plainQueries() *store.Queries {
	if w.deps.Queries != nil {
		return w.deps.Queries
	}
	return store.New(w.deps.Pool)
}

func enqueueProcessNotification(ctx context.Context, tx pgx.Tx, notification store.Notification) error {
	return insertJobTx(ctx, tx, ProcessNotificationJobArgs{
		NotificationID: notification.ID.String(),
		ProjectID:      notification.ProjectID.String(),
	}, &river.InsertOpts{MaxAttempts: 5})
}

func broadcastChannelFlags(channels []string) (hasPush bool, hasSMS bool, hasInApp bool) {
	return channelListContains(channels, "push"), channelListContains(channels, "sms"), channelListContains(channels, "in_app")
}

func countBroadcastRecipients(ctx context.Context, queries *store.Queries, broadcast store.Broadcast, channels []string, cutoff pgtype.Timestamptz) (int32, error) {
	hasPush, hasSMS, hasInApp := broadcastChannelFlags(channels)
	params := store.CountBroadcastRecipientsAllParams{
		ProjectID:        broadcast.ProjectID,
		AudienceCutoffAt: cutoff,
		HasInApp:         hasInApp,
		HasSms:           hasSMS,
		HasPush:          hasPush,
	}
	switch broadcast.AudienceType {
	case "all":
		return queries.CountBroadcastRecipientsAll(ctx, params)
	default:
		return 0, fmt.Errorf("unsupported broadcast audience type %q", broadcast.AudienceType)
	}
}

func listBroadcastRecipients(ctx context.Context, queries *store.Queries, broadcast store.Broadcast, channels []string, cutoff pgtype.Timestamptz) ([]store.Subscriber, error) {
	hasPush, hasSMS, hasInApp := broadcastChannelFlags(channels)
	params := store.ListBroadcastRecipientsAllBatchParams{
		ProjectID:        broadcast.ProjectID,
		AudienceCutoffAt: cutoff,
		HasInApp:         hasInApp,
		HasSms:           hasSMS,
		HasPush:          hasPush,
		HasCursor:        broadcast.CursorID.Valid && broadcast.CursorCreatedAt.Valid,
		CursorCreatedAt:  broadcast.CursorCreatedAt,
		CursorID:         broadcast.CursorID,
		BatchSize:        broadcastBatchSize,
	}
	switch broadcast.AudienceType {
	case "all":
		return queries.ListBroadcastRecipientsAllBatch(ctx, params)
	default:
		return nil, fmt.Errorf("unsupported broadcast audience type %q", broadcast.AudienceType)
	}
}

func broadcastNotificationInput(broadcast store.Broadcast) (CreateNotificationInput, error) {
	channels := decodeChannels(broadcast.Channels)
	var dataPayload map[string]any
	if len(broadcast.DataPayload) > 0 {
		if err := json.Unmarshal(broadcast.DataPayload, &dataPayload); err != nil {
			return CreateNotificationInput{}, fmt.Errorf("decode broadcast data payload: %w", err)
		}
	}
	var templateVariables map[string]any
	if len(broadcast.TemplateVariables) > 0 {
		if err := json.Unmarshal(broadcast.TemplateVariables, &templateVariables); err != nil {
			return CreateNotificationInput{}, fmt.Errorf("decode broadcast template variables: %w", err)
		}
	}
	var inApp *NotificationInAppOverrides
	if broadcast.InAppCategory.Valid || broadcast.InAppActionUrl.Valid || broadcast.InAppExpiresAt.Valid {
		var expiresAt *time.Time
		if broadcast.InAppExpiresAt.Valid {
			expiresAt = &broadcast.InAppExpiresAt.Time
		}
		inApp = &NotificationInAppOverrides{
			Category:  textPtr(broadcast.InAppCategory),
			ActionURL: textPtr(broadcast.InAppActionUrl),
			ExpiresAt: expiresAt,
		}
	}
	return CreateNotificationInput{
		Channels:          channels,
		Priority:          broadcast.Priority,
		FallbackToSMS:     broadcast.FallbackToSms,
		TemplateID:        broadcast.TemplateID,
		TemplateVariables: templateVariables,
		Content: NotificationContent{
			Title:       textPtr(broadcast.Title),
			Body:        textPtr(broadcast.Body),
			DataPayload: dataPayload,
			ImageURL:    textPtr(broadcast.ImageUrl),
		},
		InApp:       inApp,
		BroadcastID: broadcast.ID,
		BatchID:     broadcast.ID,
		AdminKeyID:  broadcast.AdminKeyID,
	}, nil
}
