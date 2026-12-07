package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/ossydotpy/noti/server/internal/store"
)

type createDeviceBody struct {
	PushToken            *string `json:"push_token,omitempty"`
	Platform             *string `json:"platform,omitempty"`
	SubscriberExternalID *string `json:"subscriber_external_id,omitempty"`
	SubscriberID         *string `json:"subscriber_id,omitempty"`
}

type createDeviceInput struct {
	Body createDeviceBody
}

type createDeviceOutput struct {
	Status int
	Body   DeviceResponse
}

type deleteDeviceInput struct {
	ID string `path:"id"`
}

type deleteDeviceOutput struct {
	Status int
}

func registerDeviceHandlers(api huma.API, deps RouterDeps) {
	huma.Register(api, huma.Operation{
		OperationID: "createDevice",
		Method:      http.MethodPost,
		Path:        "/api/v1/devices",
		Summary:     "Register a device",
	}, func(ctx context.Context, input *createDeviceInput) (*createDeviceOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		body := input.Body
		fields := map[string]string{}
		if body.PushToken == nil || *body.PushToken == "" {
			fields["push_token"] = "push_token is required"
		}
		if body.Platform == nil || (*body.Platform != "android" && *body.Platform != "ios" && *body.Platform != "web") {
			fields["platform"] = "platform must be one of android, ios, web"
		}
		hasExternalID := body.SubscriberExternalID != nil
		hasSubscriberID := body.SubscriberID != nil
		if hasExternalID == hasSubscriberID {
			fields["subscriber_external_id"] = "exactly one of subscriber_external_id or subscriber_id is required"
			fields["subscriber_id"] = "exactly one of subscriber_external_id or subscriber_id is required"
		}
		if len(fields) > 0 {
			return nil, newValidationProblem(fields)
		}
		var subscriber store.Subscriber
		var err error
		if hasExternalID {
			subscriber, err = deps.Queries.GetSubscriberByExternalID(ctx, store.GetSubscriberByExternalIDParams{
				ProjectID:  projectID,
				ExternalID: *body.SubscriberExternalID,
			})
		} else {
			subscriberID, valid := parseUUID(*body.SubscriberID)
			if !valid {
				return nil, newProblem(http.StatusNotFound, "subscriber not found")
			}
			subscriber, err = deps.Queries.GetSubscriberByID(ctx, store.GetSubscriberByIDParams{ID: subscriberID, ProjectID: projectID})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "subscriber not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get subscriber")
		}
		row, err := deps.Queries.UpsertDevice(ctx, store.UpsertDeviceParams{
			ProjectID:    projectID,
			SubscriberID: subscriber.ID,
			PushToken:    *body.PushToken,
			Platform:     *body.Platform,
		})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to register device")
		}
		status := http.StatusOK
		if row.Inserted {
			status = http.StatusCreated
		}
		return &createDeviceOutput{Status: status, Body: deviceToResponse(upsertedDeviceRowToDevice(row))}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "deleteDevice",
		Method:      http.MethodDelete,
		Path:        "/api/v1/devices/{id}",
		Summary:     "Delete a device",
	}, func(ctx context.Context, input *deleteDeviceInput) (*deleteDeviceOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		deviceID, valid := parseUUID(input.ID)
		if !valid {
			return nil, newProblem(http.StatusNotFound, "device not found")
		}
		_, err := deps.Queries.SoftDeleteDevice(ctx, store.SoftDeleteDeviceParams{ID: deviceID, ProjectID: projectID})
		if err == nil {
			return &deleteDeviceOutput{Status: http.StatusNoContent}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusInternalServerError, "failed to delete device")
		}
		if _, err := deps.Queries.GetDeviceByID(ctx, store.GetDeviceByIDParams{ID: deviceID, ProjectID: projectID}); err == nil {
			return &deleteDeviceOutput{Status: http.StatusNoContent}, nil
		}
		return nil, newProblem(http.StatusNotFound, "device not found")
	})
}
