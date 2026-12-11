package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

type adminNotificationBatchInput struct {
	Slug    string `path:"slug"`
	BatchID string `path:"batch_id"`
}

type adminNotificationBatchOutput struct {
	Body NotificationBatchResponse
}

type NotificationBatchResponse struct {
	BatchID         string                  `json:"batch_id"`
	FirstCreatedAt  time.Time               `json:"first_created_at"`
	LastCreatedAt   time.Time               `json:"last_created_at"`
	Total           int                     `json:"total"`
	StatusCounts    map[string]int          `json:"status_counts"`
	DeliverySummary DeliverySummaryResponse `json:"delivery_summary"`
}

func registerAdminNotificationBatchHandlers(readAPI huma.API, deps RouterDeps) {
	huma.Register(readAPI, huma.Operation{
		OperationID: "adminGetNotificationBatch",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/notifications/batches/{batch_id}",
		Summary:     "Get a notification batch summary",
	}, func(ctx context.Context, input *adminNotificationBatchInput) (*adminNotificationBatchOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		batchID, valid := parseUUID(input.BatchID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "batch not found")
		}
		window, err := deps.Queries.NotificationBatchWindow(ctx, store.NotificationBatchWindowParams{ProjectID: project.ID, BatchID: batchID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to read batch")
		}
		if window.Total == 0 {
			return nil, problem.New(http.StatusNotFound, "batch not found")
		}
		statusRows, err := deps.Queries.NotificationBatchStatusCounts(ctx, store.NotificationBatchStatusCountsParams{ProjectID: project.ID, BatchID: batchID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to count batch statuses")
		}
		deliveryRows, err := deps.Queries.NotificationBatchDeliveryCounts(ctx, store.NotificationBatchDeliveryCountsParams{ProjectID: project.ID, BatchID: batchID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to count batch deliveries")
		}
		statusCounts := map[string]int{
			string(lifecycle.NotificationScheduled):  0,
			string(lifecycle.NotificationPending):    0,
			string(lifecycle.NotificationProcessing): 0,
			string(lifecycle.NotificationCompleted):  0,
			string(lifecycle.NotificationFailed):     0,
		}
		for _, row := range statusRows {
			statusCounts[row.Status] = int(row.Count)
		}
		deliveryCounts := make([]store.DeliveryStatusCountsRow, 0, len(deliveryRows))
		for _, row := range deliveryRows {
			deliveryCounts = append(deliveryCounts, store.DeliveryStatusCountsRow{Status: row.Status, Count: row.Count})
		}
		return &adminNotificationBatchOutput{Body: NotificationBatchResponse{
			BatchID:         batchID.String(),
			FirstCreatedAt:  window.FirstCreatedAt.Time,
			LastCreatedAt:   window.LastCreatedAt.Time,
			Total:           int(window.Total),
			StatusCounts:    statusCounts,
			DeliverySummary: deliverySummaryFromCounts(deliveryCounts),
		}}, nil
	})

}
