package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/store"
)

type SubscriberUpsertBody struct {
	ExternalID  *string `json:"external_id,omitempty"`
	FirstName   *string `json:"first_name,omitempty"`
	LastName    *string `json:"last_name,omitempty"`
	Email       *string `json:"email,omitempty"`
	PhoneNumber *string `json:"phone_number,omitempty"`
	Timezone    *string `json:"timezone,omitempty"`
	Locale      *string `json:"locale,omitempty"`
	Data        any     `json:"data,omitempty"`
	IsActive    *bool   `json:"is_active,omitempty"`

	present map[string]bool
	nulls   map[string]bool
	dataRaw json.RawMessage
}

func (body *SubscriberUpsertBody) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	body.present = map[string]bool{}
	body.nulls = map[string]bool{}
	for name, value := range fields {
		body.present[name] = true
		if strings.TrimSpace(string(value)) == "null" {
			body.nulls[name] = true
		}
	}
	decodeString := func(name string, target **string) error {
		value, present := fields[name]
		if !present || strings.TrimSpace(string(value)) == "null" {
			return nil
		}
		var decoded string
		if err := json.Unmarshal(value, &decoded); err != nil {
			return fmt.Errorf("field %s must be a string", name)
		}
		*target = &decoded
		return nil
	}
	if err := decodeString("external_id", &body.ExternalID); err != nil {
		return err
	}
	if err := decodeString("first_name", &body.FirstName); err != nil {
		return err
	}
	if err := decodeString("last_name", &body.LastName); err != nil {
		return err
	}
	if err := decodeString("email", &body.Email); err != nil {
		return err
	}
	if err := decodeString("phone_number", &body.PhoneNumber); err != nil {
		return err
	}
	if err := decodeString("timezone", &body.Timezone); err != nil {
		return err
	}
	if err := decodeString("locale", &body.Locale); err != nil {
		return err
	}
	if value, present := fields["data"]; present {
		body.dataRaw = append(json.RawMessage(nil), value...)
		var decoded any
		if err := json.Unmarshal(value, &decoded); err == nil {
			body.Data = decoded
		}
	}
	if value, present := fields["is_active"]; present && strings.TrimSpace(string(value)) != "null" {
		var decoded bool
		if err := json.Unmarshal(value, &decoded); err != nil {
			return fmt.Errorf("field is_active must be a boolean")
		}
		body.IsActive = &decoded
	}
	return nil
}

func (body SubscriberUpsertBody) isPresent(name string) bool {
	return body.present[name]
}

func (body SubscriberUpsertBody) isNull(name string) bool {
	return body.nulls[name]
}

type upsertSubscriberInput struct {
	Body SubscriberUpsertBody
}

type upsertSubscriberOutput struct {
	Status int
	Body   SubscriberResponse
}

type listSubscribersInput struct {
	ExternalID  string `query:"external_id"`
	Email       string `query:"email"`
	PhoneNumber string `query:"phone_number"`
	Cursor      string `query:"cursor"`
	Limit       string `query:"limit"`
}

type listSubscribersOutput struct {
	Body listSubscribersBody
}

type listSubscribersBody struct {
	Data       []SubscriberResponse `json:"data"`
	NextCursor *string              `json:"next_cursor"`
}

type getSubscriberInput struct {
	ID string `path:"id"`
}

type getSubscriberOutput struct {
	Body SubscriberDetailResponse
}

type subscriberCursor struct {
	CreatedAt time.Time `json:"created_at"`
	ID        string    `json:"id"`
}

func encodeSubscriberCursor(subscriber store.Subscriber) string {
	encoded, err := json.Marshal(subscriberCursor{CreatedAt: subscriber.CreatedAt.Time, ID: subscriber.ID.String()})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeSubscriberCursor(cursor string) (subscriberCursor, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return subscriberCursor{}, false
	}
	var parsed subscriberCursor
	if err := json.Unmarshal(decoded, &parsed); err != nil {
		return subscriberCursor{}, false
	}
	if _, ok := parseUUID(parsed.ID); !ok {
		return subscriberCursor{}, false
	}
	return parsed, true
}

func nullableTextParam(body SubscriberUpsertBody, field string, value *string) (bool, pgtype.Text) {
	if !body.isPresent(field) {
		return false, pgtype.Text{}
	}
	if value == nil {
		return true, pgtype.Text{}
	}
	return true, pgtype.Text{String: *value, Valid: true}
}

func registerSubscriberHandlers(api huma.API, deps RouterDeps) {
	huma.Register(api, huma.Operation{
		OperationID: "upsertSubscriber",
		Method:      http.MethodPost,
		Path:        "/api/v1/subscribers",
		Summary:     "Create or update a subscriber",
	}, func(ctx context.Context, input *upsertSubscriberInput) (*upsertSubscriberOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		body := input.Body
		fields := map[string]string{}
		if !body.isPresent("external_id") || body.isNull("external_id") || body.ExternalID == nil || *body.ExternalID == "" {
			fields["external_id"] = "external_id is required"
		}
		if body.isPresent("timezone") && body.isNull("timezone") {
			fields["timezone"] = "timezone must not be null"
		}
		if body.isPresent("locale") && body.isNull("locale") {
			fields["locale"] = "locale must not be null"
		}
		if body.isPresent("is_active") && body.isNull("is_active") {
			fields["is_active"] = "is_active must not be null"
		}
		if len(fields) > 0 {
			return nil, newValidationProblem(fields)
		}
		setEmail, email := nullableTextParam(body, "email", body.Email)
		setFirstName, firstName := nullableTextParam(body, "first_name", body.FirstName)
		setLastName, lastName := nullableTextParam(body, "last_name", body.LastName)
		setPhoneNumber, phoneNumber := nullableTextParam(body, "phone_number", body.PhoneNumber)
		params := store.UpsertSubscriberParams{
			ProjectID:      projectID,
			ExternalID:     *body.ExternalID,
			SetEmail:       setEmail,
			Email:          email,
			SetFirstName:   setFirstName,
			FirstName:      firstName,
			SetLastName:    setLastName,
			LastName:       lastName,
			SetPhoneNumber: setPhoneNumber,
			PhoneNumber:    phoneNumber,
			SetTimezone:    body.isPresent("timezone"),
			SetLocale:      body.isPresent("locale"),
			SetIsActive:    body.isPresent("is_active"),
		}
		if body.Timezone != nil {
			params.Timezone = pgtype.Text{String: *body.Timezone, Valid: true}
		}
		if body.Locale != nil {
			params.Locale = pgtype.Text{String: *body.Locale, Valid: true}
		}
		if body.IsActive != nil {
			params.IsActive = pgtype.Bool{Bool: *body.IsActive, Valid: true}
		}
		if body.isPresent("data") {
			params.SetData = true
			if body.isNull("data") {
				params.Data = []byte("{}")
			} else {
				params.Data = []byte(body.dataRaw)
			}
		}
		row, err := deps.Queries.UpsertSubscriber(ctx, params)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to upsert subscriber")
		}
		status := http.StatusOK
		if row.Inserted {
			status = http.StatusCreated
		}
		return &upsertSubscriberOutput{Status: status, Body: subscriberToResponse(upsertedSubscriberRowToSubscriber(row))}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listSubscribers",
		Method:      http.MethodGet,
		Path:        "/api/v1/subscribers",
		Summary:     "List subscribers",
	}, func(ctx context.Context, input *listSubscribersInput) (*listSubscribersOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		fields := map[string]string{}
		limit := 50
		if input.Limit != "" {
			parsedLimit, err := strconv.Atoi(input.Limit)
			if err != nil {
				fields["limit"] = "limit must be an integer between 1 and 100"
			} else if parsedLimit < 1 || parsedLimit > 100 {
				fields["limit"] = "limit must be between 1 and 100"
			} else {
				limit = parsedLimit
			}
		}
		var cursor subscriberCursor
		hasCursor := false
		if input.Cursor != "" {
			parsed, valid := decodeSubscriberCursor(input.Cursor)
			if !valid {
				fields["cursor"] = "cursor is invalid"
			} else {
				cursor = parsed
				hasCursor = true
			}
		}
		if len(fields) > 0 {
			return nil, newValidationProblem(fields)
		}
		params := store.ListSubscribersCursorParams{
			ProjectID:  projectID,
			LimitCount: int32(limit + 1),
			HasCursor:  hasCursor,
		}
		if input.ExternalID != "" {
			params.HasExternalID = true
			params.ExternalID = pgtype.Text{String: input.ExternalID, Valid: true}
		}
		if input.Email != "" {
			params.HasEmail = true
			params.Email = pgtype.Text{String: input.Email, Valid: true}
		}
		if input.PhoneNumber != "" {
			params.HasPhoneNumber = true
			params.PhoneNumber = pgtype.Text{String: input.PhoneNumber, Valid: true}
		}
		if hasCursor {
			cursorID, _ := parseUUID(cursor.ID)
			params.CursorCreatedAt = pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: true}
			params.CursorID = cursorID
		}
		rows, err := deps.Queries.ListSubscribersCursor(ctx, params)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list subscribers")
		}
		data := make([]SubscriberResponse, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeSubscriberCursor(rows[limit-1])
				nextCursor = &encoded
				break
			}
			data = append(data, subscriberToResponse(row))
		}
		return &listSubscribersOutput{Body: listSubscribersBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getSubscriber",
		Method:      http.MethodGet,
		Path:        "/api/v1/subscribers/{id}",
		Summary:     "Get a subscriber with devices",
	}, func(ctx context.Context, input *getSubscriberInput) (*getSubscriberOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriberID, valid := parseUUID(input.ID)
		if !valid {
			return nil, newProblem(http.StatusNotFound, "subscriber not found")
		}
		subscriber, err := deps.Queries.GetSubscriberByID(ctx, store.GetSubscriberByIDParams{ID: subscriberID, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "subscriber not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get subscriber")
		}
		devices, err := deps.Queries.ListDevicesBySubscriber(ctx, store.ListDevicesBySubscriberParams{SubscriberID: subscriberID, ProjectID: projectID})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list devices")
		}
		deviceResponses := make([]DeviceResponse, 0, len(devices))
		for _, device := range devices {
			deviceResponses = append(deviceResponses, deviceToResponse(device))
		}
		return &getSubscriberOutput{Body: SubscriberDetailResponse{
			SubscriberResponse: subscriberToResponse(subscriber),
			Devices:            deviceResponses,
		}}, nil
	})
}
