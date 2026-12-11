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
	"github.com/ossydotpy/noti/server/internal/rendering"
	"github.com/ossydotpy/noti/server/internal/store"
)

type NotificationContent struct {
	Title       *string
	Body        *string
	DataPayload map[string]any
	ImageURL    *string
}

type NotificationInAppOverrides struct {
	Category  *string
	ActionURL *string
	ExpiresAt *time.Time
}

type CreateNotificationInput struct {
	Channels          []string
	Priority          string
	FallbackToSMS     bool
	ScheduledAt       *time.Time
	TemplateID        pgtype.UUID
	TemplateVariables map[string]any
	Content           NotificationContent
	InApp             *NotificationInAppOverrides
	BroadcastID       pgtype.UUID
	BatchID           pgtype.UUID
	AdminKeyID        pgtype.UUID
}

type ProcessJobEnqueuer func(ctx context.Context, tx pgx.Tx, notification store.Notification) error

func ProcessJobEnqueuerFromClient(client *river.Client[pgx.Tx]) ProcessJobEnqueuer {
	return func(ctx context.Context, tx pgx.Tx, notification store.Notification) error {
		if client == nil {
			return fmt.Errorf("river client is not configured")
		}
		_, err := client.InsertTx(ctx, tx, ProcessNotificationJobArgs{
			NotificationID: notification.ID.String(),
			ProjectID:      notification.ProjectID.String(),
		}, &river.InsertOpts{MaxAttempts: 5})
		return err
	}
}

func ProcessJobEnqueuerFromContext() ProcessJobEnqueuer {
	return enqueueProcessNotification
}

func textPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func CreateNotificationInTx(ctx context.Context, queries *store.Queries, tx pgx.Tx, enqueueProcess ProcessJobEnqueuer, projectID pgtype.UUID, subscriber store.Subscriber, input CreateNotificationInput) (store.Notification, bool, error) {
	renderingSubscriber := rendering.Subscriber{
		FirstName:  textPtr(subscriber.FirstName),
		LastName:   textPtr(subscriber.LastName),
		Email:      textPtr(subscriber.Email),
		ExternalID: subscriber.ExternalID,
	}
	var title *string
	if input.Content.Title != nil {
		rendered := rendering.RenderString(*input.Content.Title, renderingSubscriber, input.TemplateVariables)
		title = &rendered
	}
	var renderedBody *string
	if input.Content.Body != nil {
		rendered := rendering.RenderString(*input.Content.Body, renderingSubscriber, input.TemplateVariables)
		renderedBody = &rendered
	}
	dataPayload := rendering.RenderPayload(input.Content.DataPayload, renderingSubscriber, input.TemplateVariables)
	channelsJSON, err := json.Marshal(input.Channels)
	if err != nil {
		return store.Notification{}, false, err
	}
	dataJSON, err := json.Marshal(dataPayload)
	if err != nil {
		return store.Notification{}, false, err
	}
	now := time.Now().UTC()
	status := lifecycle.InitialNotificationStatus(input.ScheduledAt, now)
	params := store.CreateNotificationParams{
		ProjectID:     projectID,
		SubscriberID:  subscriber.ID,
		BatchID:       input.BatchID,
		AdminKeyID:    input.AdminKeyID,
		Channels:      channelsJSON,
		Priority:      input.Priority,
		Status:        string(status),
		FallbackToSms: input.FallbackToSMS,
		DataPayload:   dataJSON,
	}
	if title != nil {
		params.Title = pgtype.Text{String: *title, Valid: true}
	}
	if renderedBody != nil {
		params.Body = pgtype.Text{String: *renderedBody, Valid: true}
	}
	if input.Content.ImageURL != nil {
		params.ImageUrl = pgtype.Text{String: *input.Content.ImageURL, Valid: true}
	}
	if input.ScheduledAt != nil {
		params.ScheduledAt = pgtype.Timestamptz{Time: *input.ScheduledAt, Valid: true}
	}
	if input.TemplateID.Valid {
		params.TemplateID = input.TemplateID
	}
	if input.InApp != nil {
		if input.InApp.Category != nil {
			params.InAppCategory = pgtype.Text{String: *input.InApp.Category, Valid: true}
		}
		if input.InApp.ActionURL != nil {
			params.InAppActionUrl = pgtype.Text{String: *input.InApp.ActionURL, Valid: true}
		}
		if input.InApp.ExpiresAt != nil {
			params.InAppExpiresAt = pgtype.Timestamptz{Time: *input.InApp.ExpiresAt, Valid: true}
		}
	}
	var notification store.Notification
	if input.BroadcastID.Valid {
		broadcastParams := store.CreateBroadcastNotificationParams{
			ProjectID:      params.ProjectID,
			SubscriberID:   params.SubscriberID,
			BroadcastID:    input.BroadcastID,
			BatchID:        params.BatchID,
			AdminKeyID:     params.AdminKeyID,
			Channels:       params.Channels,
			Priority:       params.Priority,
			Status:         params.Status,
			FallbackToSms:  params.FallbackToSms,
			Title:          params.Title,
			Body:           params.Body,
			DataPayload:    params.DataPayload,
			ImageUrl:       params.ImageUrl,
			ScheduledAt:    params.ScheduledAt,
			TemplateID:     params.TemplateID,
			InAppCategory:  params.InAppCategory,
			InAppActionUrl: params.InAppActionUrl,
			InAppExpiresAt: params.InAppExpiresAt,
		}
		notification, err = queries.CreateBroadcastNotification(ctx, broadcastParams)
		if errors.Is(err, pgx.ErrNoRows) {
			return store.Notification{}, false, nil
		}
	} else {
		notification, err = queries.CreateNotification(ctx, params)
	}
	if err != nil {
		return store.Notification{}, false, err
	}
	if status == lifecycle.NotificationPending {
		if enqueueProcess == nil {
			return store.Notification{}, false, fmt.Errorf("river client is not configured")
		}
		if err := enqueueProcess(ctx, tx, notification); err != nil {
			return store.Notification{}, false, fmt.Errorf("enqueue process notification job: %w", err)
		}
	}
	return notification, true, nil
}
