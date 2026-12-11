package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

type adminNotificationListInput struct {
	Slug    string `path:"slug"`
	Limit   string `query:"limit"`
	Cursor  string `query:"cursor"`
	Status  string `query:"status"`
	Channel string `query:"channel"`
	BatchID string `query:"batch_id"`
}

type adminNotificationListBody struct {
	Data       []AdminNotificationResponse `json:"data"`
	NextCursor *string                     `json:"next_cursor"`
}

type adminNotificationListOutput struct {
	Body adminNotificationListBody
}

type adminNotificationDetailInput struct {
	Slug string `path:"slug"`
	ID   string `path:"id"`
}

type adminNotificationDetailOutput struct {
	Body AdminNotificationDetailResponse
}

type AdminNotificationResponse struct {
	NotificationResponse
	SubscriberExternalID string  `json:"subscriber_external_id"`
	BatchID              string  `json:"batch_id"`
	AdminKeyName         *string `json:"admin_key_name"`
}

type AdminNotificationDetailResponse struct {
	AdminNotificationResponse
	DeliverySummary DeliverySummaryResponse `json:"delivery_summary"`
	Deliveries      []DeliveryResponse      `json:"deliveries"`
}

type notificationCursor struct {
	CreatedAt time.Time `json:"created_at"`
	ID        string    `json:"id"`
}

func encodeNotificationCursor(createdAt time.Time, id string) string {
	encoded, err := json.Marshal(notificationCursor{CreatedAt: createdAt, ID: id})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeNotificationCursor(cursor string) (notificationCursor, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return notificationCursor{}, false
	}
	var parsed notificationCursor
	if err := json.Unmarshal(decoded, &parsed); err != nil {
		return notificationCursor{}, false
	}
	if _, ok := parseUUID(parsed.ID); !ok {
		return notificationCursor{}, false
	}
	return parsed, true
}

func validNotificationStatus(value string) bool {
	switch lifecycle.NotificationStatus(value) {
	case lifecycle.NotificationScheduled, lifecycle.NotificationPending, lifecycle.NotificationProcessing, lifecycle.NotificationCompleted, lifecycle.NotificationFailed:
		return true
	default:
		return false
	}
}

func validChannel(value string) bool {
	return value == "push" || value == "sms" || value == "in_app"
}

func maskTargetAddress(value string) string {
	const visible = 4
	runes := []rune(value)
	if len(runes) <= visible {
		return strings.Repeat("\u2022", len(runes))
	}
	return strings.Repeat("\u2022", len(runes)-visible) + string(runes[len(runes)-visible:])
}

func redactedDeliveryToResponse(delivery store.Delivery) DeliveryResponse {
	response := deliveryToResponse(delivery)
	if !delivery.TargetAddress.Valid || delivery.TargetAddress.String == "" {
		return response
	}
	masked := maskTargetAddress(delivery.TargetAddress.String)
	response.TargetAddress = &masked
	if delivery.ErrorMessage.Valid {
		redacted := strings.ReplaceAll(delivery.ErrorMessage.String, delivery.TargetAddress.String, masked)
		response.ErrorMessage = &redacted
	}
	return response
}

func deliverySummaryFromCounts(rows []store.DeliveryStatusCountsRow) DeliverySummaryResponse {
	summary := DeliverySummaryResponse{}
	for _, row := range rows {
		summary.Total += int(row.Count)
		switch lifecycle.DeliveryStatus(row.Status) {
		case lifecycle.DeliveryPending:
			summary.Pending = int(row.Count)
		case lifecycle.DeliverySent:
			summary.Sent = int(row.Count)
		case lifecycle.DeliveryDelivered:
			summary.Delivered = int(row.Count)
		case lifecycle.DeliveryFailed:
			summary.Failed = int(row.Count)
		}
	}
	return summary
}

func adminNotificationToResponse(notification store.Notification, subscriberExternalID string, adminKeyName *string) AdminNotificationResponse {
	return AdminNotificationResponse{
		NotificationResponse: notificationToResponse(notification),
		SubscriberExternalID: subscriberExternalID,
		BatchID:              notification.BatchID.String(),
		AdminKeyName:         adminKeyName,
	}
}

func registerAdminNotificationActivityHandlers(readAPI huma.API, deps RouterDeps) {
	huma.Register(readAPI, huma.Operation{
		OperationID: "adminListNotifications",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/notifications",
		Summary:     "List notifications in a project",
	}, func(ctx context.Context, input *adminNotificationListInput) (*adminNotificationListOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := map[string]string{}
		limit := 50
		if input.Limit != "" {
			parsedLimit, err := strconv.Atoi(input.Limit)
			if err != nil || parsedLimit < 1 || parsedLimit > 100 {
				fields["limit"] = "limit must be between 1 and 100"
			} else {
				limit = parsedLimit
			}
		}
		params := store.ListNotificationsCursorParams{
			ProjectID:  project.ID,
			LimitCount: int32(limit + 1),
		}
		if input.Status != "" {
			if !validNotificationStatus(input.Status) {
				fields["status"] = "status is invalid"
			} else {
				params.HasStatus = true
				params.Status = pgtype.Text{String: input.Status, Valid: true}
			}
		}
		if input.Channel != "" {
			if !validChannel(input.Channel) {
				fields["channel"] = "channel is invalid"
			} else {
				params.HasChannel = true
				params.Channel = pgtype.Text{String: input.Channel, Valid: true}
			}
		}
		if input.BatchID != "" {
			batchID, valid := parseUUID(input.BatchID)
			if !valid {
				fields["batch_id"] = "batch_id must be a valid UUID"
			} else {
				params.HasBatch = true
				params.BatchID = batchID
			}
		}
		if input.Cursor != "" {
			cursor, valid := decodeNotificationCursor(input.Cursor)
			if !valid {
				fields["cursor"] = "cursor is invalid"
			} else {
				cursorID, _ := parseUUID(cursor.ID)
				params.HasCursor = true
				params.CursorCreatedAt = pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: true}
				params.CursorID = cursorID
			}
		}
		if len(fields) > 0 {
			return nil, problem.NewValidation(fields)
		}
		rows, err := deps.Queries.ListNotificationsCursor(ctx, params)
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list notifications")
		}
		data := make([]AdminNotificationResponse, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeNotificationCursor(rows[limit-1].Notification.CreatedAt.Time, rows[limit-1].Notification.ID.String())
				nextCursor = &encoded
				break
			}
			data = append(data, adminNotificationToResponse(row.Notification, row.SubscriberExternalID, textToPtr(row.AdminKeyName)))
		}
		return &adminNotificationListOutput{Body: adminNotificationListBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminGetNotification",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/notifications/{id}",
		Summary:     "Get a notification with redacted deliveries",
	}, func(ctx context.Context, input *adminNotificationDetailInput) (*adminNotificationDetailOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		notificationID, valid := parseUUID(input.ID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "notification not found")
		}
		row, err := deps.Queries.GetAdminNotificationByID(ctx, store.GetAdminNotificationByIDParams{ID: notificationID, ProjectID: project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, problem.New(http.StatusNotFound, "notification not found")
		}
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to get notification")
		}
		countRows, err := deps.Queries.DeliveryStatusCounts(ctx, store.DeliveryStatusCountsParams{NotificationID: notificationID, ProjectID: project.ID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to count deliveries")
		}
		deliveryRows, err := deps.Queries.ListDeliveriesByNotification(ctx, store.ListDeliveriesByNotificationParams{NotificationID: notificationID, ProjectID: project.ID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list deliveries")
		}
		deliveries := make([]DeliveryResponse, 0, len(deliveryRows))
		for _, delivery := range deliveryRows {
			deliveries = append(deliveries, redactedDeliveryToResponse(delivery))
		}
		return &adminNotificationDetailOutput{Body: AdminNotificationDetailResponse{
			AdminNotificationResponse: adminNotificationToResponse(row.Notification, row.SubscriberExternalID, textToPtr(row.AdminKeyName)),
			DeliverySummary:           deliverySummaryFromCounts(countRows),
			Deliveries:                deliveries,
		}}, nil
	})

}
