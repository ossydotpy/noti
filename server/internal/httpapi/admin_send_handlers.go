package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

type adminSendSubscriberInput struct {
	Slug string `path:"slug"`
	Body SendRequestBody
}

type adminSendSubscriberOutput struct {
	Status int
	Body   AdminNotificationResponse
}

type adminSendTopicInput struct {
	Slug  string `path:"slug"`
	Topic string `path:"topic"`
	Body  TopicSendRequestBody
}

type adminSendTopicOutput struct {
	Status int
	Body   AdminTopicsSendResponse
}

type AdminTopicsSendResponse struct {
	TopicSlug       string   `json:"topic_slug"`
	Channels        []string `json:"channels" enum:"push,sms,in_app"`
	SubscriberCount int      `json:"subscriber_count"`
	NotificationIDs []string `json:"notification_ids"`
	BatchID         string   `json:"batch_id"`
}

func registerAdminSendHandlers(sendAPI huma.API, deps RouterDeps) {
	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminSendNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/notifications/send",
		Summary:       "Send a notification to one subscriber",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *adminSendSubscriberInput) (*adminSendSubscriberOutput, error) {
		identity, err := adminIdentityOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		name := identity.Name
		status, rawBody, err := sendSubscriberNotification(ctx, deps, project.ID, sendActor{AdminKeyID: identity.KeyID}, input.Body, func(notification store.Notification, subscriberExternalID string) ([]byte, error) {
			return json.Marshal(adminNotificationToResponse(notification, subscriberExternalID, &name))
		})
		if err != nil {
			return nil, sendProblem(err, "failed to validate send request")
		}
		var response AdminNotificationResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &adminSendSubscriberOutput{Status: status, Body: response}, nil
	})

	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminSendTopicNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/topics/{topic}/send",
		Summary:       "Send a notification to a topic",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *adminSendTopicInput) (*adminSendTopicOutput, error) {
		identity, err := adminIdentityOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		status, rawBody, err := sendTopicNotification(ctx, deps, project.ID, sendActor{AdminKeyID: identity.KeyID}, input.Topic, input.Body.toSendRequestBody(), func(topicSlug string, channels []string, batchID pgtype.UUID, notifications []store.Notification) ([]byte, error) {
			response := AdminTopicsSendResponse{
				TopicSlug:       topicSlug,
				Channels:        append([]string(nil), channels...),
				NotificationIDs: make([]string, 0, len(notifications)),
				SubscriberCount: len(notifications),
				BatchID:         batchID.String(),
			}
			if response.Channels == nil {
				response.Channels = []string{}
			}
			for _, notification := range notifications {
				response.NotificationIDs = append(response.NotificationIDs, notification.ID.String())
			}
			return json.Marshal(response)
		})
		if err != nil {
			return nil, sendProblem(err, "failed to validate send request")
		}
		var response AdminTopicsSendResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &adminSendTopicOutput{Status: status, Body: response}, nil
	})

}
