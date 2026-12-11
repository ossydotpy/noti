package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

type BroadcastAudienceInput struct {
	Type *string `json:"type,omitempty"`
}

type BroadcastRequestBody struct {
	Audience          *BroadcastAudienceInput `json:"audience,omitempty"`
	Channels          []string                `json:"channels,omitempty" enum:"push,sms,in_app"`
	Content           *SendContent            `json:"content,omitempty"`
	TemplateID        *string                 `json:"template_id,omitempty"`
	TemplateName      *string                 `json:"template_name,omitempty"`
	TemplateVariables map[string]any          `json:"template_variables,omitempty" doc:"Per-key overrides of the template's stored variables."`
	Priority          *string                 `json:"priority,omitempty" enum:"high,normal" default:"normal"`
	FallbackToSMS     bool                    `json:"fallback_to_sms,omitempty"`
	ScheduledAt       *time.Time              `json:"scheduled_at,omitempty"`
	InApp             *InAppOverrides         `json:"in_app,omitempty"`
}

func (body BroadcastRequestBody) toSendRequestBody() SendRequestBody {
	return SendRequestBody{
		Channels:          body.Channels,
		Content:           body.Content,
		TemplateID:        body.TemplateID,
		TemplateName:      body.TemplateName,
		TemplateVariables: body.TemplateVariables,
		Priority:          body.Priority,
		FallbackToSMS:     body.FallbackToSMS,
		ScheduledAt:       body.ScheduledAt,
		InApp:             body.InApp,
	}
}

func broadcastAudienceType(body BroadcastRequestBody) (string, error) {
	if body.Audience == nil || body.Audience.Type == nil || *body.Audience.Type == "" {
		return "all", nil
	}
	if *body.Audience.Type == "all" {
		return "all", nil
	}
	return "", problem.NewValidation(map[string]string{"audience": fmt.Sprintf("unsupported audience type '%s'", *body.Audience.Type)})
}

type createBroadcastInput struct {
	Body BroadcastRequestBody
}

type createBroadcastOutput struct {
	Status int
	Body   BroadcastResponse
}

type getBroadcastInput struct {
	ID string `path:"id"`
}

type getBroadcastOutput struct {
	Body BroadcastResponse
}

type cancelBroadcastInput struct {
	ID string `path:"id"`
}

type cancelBroadcastOutput struct {
	Status int
	Body   BroadcastResponse
}

type listBroadcastsInput struct {
	Cursor string `query:"cursor"`
	Limit  string `query:"limit"`
}

type listBroadcastsOutput struct {
	Body listBroadcastsBody
}

type listBroadcastsBody struct {
	Data       []BroadcastResponse `json:"data"`
	NextCursor *string             `json:"next_cursor"`
}

type broadcastCursor struct {
	CreatedAt time.Time `json:"created_at"`
	ID        string    `json:"id"`
}

func encodeBroadcastCursor(broadcast store.Broadcast) string {
	encoded, err := json.Marshal(broadcastCursor{CreatedAt: broadcast.CreatedAt.Time, ID: broadcast.ID.String()})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeBroadcastCursor(cursor string) (broadcastCursor, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return broadcastCursor{}, false
	}
	var parsed broadcastCursor
	if err := json.Unmarshal(decoded, &parsed); err != nil {
		return broadcastCursor{}, false
	}
	if _, ok := parseUUID(parsed.ID); !ok {
		return broadcastCursor{}, false
	}
	return parsed, true
}

func broadcastParams(projectID pgtype.UUID, audienceType string, body BroadcastRequestBody, validated validatedSend, expectedCount int32) (store.CreateBroadcastParams, error) {
	channelsJSON, err := json.Marshal(body.Channels)
	if err != nil {
		return store.CreateBroadcastParams{}, err
	}
	dataPayload := validated.Source.DataPayload
	if dataPayload == nil {
		dataPayload = map[string]any{}
	}
	dataJSON, err := json.Marshal(dataPayload)
	if err != nil {
		return store.CreateBroadcastParams{}, err
	}
	variables := validated.Variables
	if variables == nil {
		variables = map[string]any{}
	}
	variablesJSON, err := json.Marshal(variables)
	if err != nil {
		return store.CreateBroadcastParams{}, err
	}
	params := store.CreateBroadcastParams{
		ProjectID:         projectID,
		AudienceType:      audienceType,
		Channels:          channelsJSON,
		Priority:          validated.Priority,
		FallbackToSms:     body.FallbackToSMS,
		DataPayload:       dataJSON,
		TemplateVariables: variablesJSON,
		ExpectedCount:     expectedCount,
	}
	if validated.Source.Title != nil {
		params.Title = pgtype.Text{String: *validated.Source.Title, Valid: true}
	}
	if validated.Source.Body != nil {
		params.Body = pgtype.Text{String: *validated.Source.Body, Valid: true}
	}
	if validated.Source.ImageURL != nil {
		params.ImageUrl = pgtype.Text{String: *validated.Source.ImageURL, Valid: true}
	}
	if validated.Template != nil {
		params.TemplateID = pgtype.UUID{Bytes: validated.Template.ID.Bytes, Valid: true}
	}
	if body.ScheduledAt != nil {
		params.ScheduledAt = pgtype.Timestamptz{Time: *body.ScheduledAt, Valid: true}
	}
	if body.InApp != nil {
		if body.InApp.Category != nil {
			params.InAppCategory = pgtype.Text{String: *body.InApp.Category, Valid: true}
		}
		if body.InApp.ActionURL != nil {
			params.InAppActionUrl = pgtype.Text{String: *body.InApp.ActionURL, Valid: true}
		}
		if body.InApp.ExpiresAt != nil {
			params.InAppExpiresAt = pgtype.Timestamptz{Time: *body.InApp.ExpiresAt, Valid: true}
		}
	}
	return params, nil
}

func registerBroadcastHandlers(api huma.API, deps RouterDeps) {
	huma.Register(api, huma.Operation{
		OperationID:   "createBroadcast",
		Method:        http.MethodPost,
		Path:          "/api/v1/broadcasts",
		Summary:       "Broadcast a notification to all subscribers",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *createBroadcastInput) (*createBroadcastOutput, error) {
		projectID, err := projectIDOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		audienceType, err := broadcastAudienceType(input.Body)
		if err != nil {
			return nil, err
		}
		sendBody := input.Body.toSendRequestBody()
		validated, err := validateSendRequest(ctx, deps, projectID, sendBody, false)
		if err != nil {
			if problemResponse, isProblem := err.(*problem.Problem); isProblem {
				return nil, problemResponse
			}
			return nil, problem.New(http.StatusInternalServerError, "failed to validate send request")
		}
		if deps.RiverClient == nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to create broadcast")
		}
		request, hasRequest := idempotencyFromContext(ctx)
		status, rawBody, problemResponse := runIdempotentCreate(ctx, deps, projectID, request, hasRequest, "failed to create broadcast", "failed to commit broadcast", func(ctx context.Context, txQueries *store.Queries, tx pgx.Tx) (int, []byte, error) {
			expectedCount, err := txQueries.CountBroadcastRecipientsAll(ctx, store.CountBroadcastRecipientsAllParams{
				ProjectID: projectID,
				HasInApp:  hasChannel(input.Body.Channels, "in_app"),
				HasSms:    hasChannel(input.Body.Channels, "sms"),
				HasPush:   hasChannel(input.Body.Channels, "push"),
			})
			if err != nil {
				return 0, nil, err
			}
			params, err := broadcastParams(projectID, audienceType, input.Body, validated, expectedCount)
			if err != nil {
				return 0, nil, err
			}
			broadcast, err := txQueries.CreateBroadcast(ctx, params)
			if err != nil {
				return 0, nil, err
			}
			insertOpts := &river.InsertOpts{MaxAttempts: 5}
			if input.Body.ScheduledAt != nil && input.Body.ScheduledAt.After(time.Now().UTC()) {
				insertOpts.ScheduledAt = *input.Body.ScheduledAt
			}
			if _, err := deps.RiverClient.InsertTx(ctx, tx, jobs.BroadcastFanOutJobArgs{
				BroadcastID: broadcast.ID.String(),
				ProjectID:   projectID.String(),
			}, insertOpts); err != nil {
				return 0, nil, err
			}
			responseBytes, err := json.Marshal(broadcastToResponse(broadcast))
			return http.StatusAccepted, responseBytes, err
		})
		if problemResponse != nil {
			return nil, problemResponse
		}
		var response BroadcastResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &createBroadcastOutput{Status: status, Body: response}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listBroadcasts",
		Method:      http.MethodGet,
		Path:        "/api/v1/broadcasts",
		Summary:     "List broadcasts",
	}, func(ctx context.Context, input *listBroadcastsInput) (*listBroadcastsOutput, error) {
		projectID, err := projectIDOrProblem(ctx)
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
		var cursor broadcastCursor
		hasCursor := false
		if input.Cursor != "" {
			parsed, valid := decodeBroadcastCursor(input.Cursor)
			if !valid {
				fields["cursor"] = "cursor is invalid"
			} else {
				cursor = parsed
				hasCursor = true
			}
		}
		if len(fields) > 0 {
			return nil, problem.NewValidation(fields)
		}
		params := store.ListBroadcastsCursorParams{
			ProjectID:  projectID,
			LimitCount: int32(limit + 1),
			HasCursor:  hasCursor,
		}
		if hasCursor {
			cursorID, _ := parseUUID(cursor.ID)
			params.CursorCreatedAt = pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: true}
			params.CursorID = cursorID
		}
		rows, err := deps.Queries.ListBroadcastsCursor(ctx, params)
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list broadcasts")
		}
		data := make([]BroadcastResponse, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeBroadcastCursor(rows[limit-1])
				nextCursor = &encoded
				break
			}
			data = append(data, broadcastToResponse(row))
		}
		return &listBroadcastsOutput{Body: listBroadcastsBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getBroadcast",
		Method:      http.MethodGet,
		Path:        "/api/v1/broadcasts/{id}",
		Summary:     "Get a broadcast",
	}, func(ctx context.Context, input *getBroadcastInput) (*getBroadcastOutput, error) {
		projectID, err := projectIDOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		broadcastID, valid := parseUUID(input.ID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "broadcast not found")
		}
		broadcast, err := deps.Queries.GetBroadcastByID(ctx, store.GetBroadcastByIDParams{ID: broadcastID, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, problem.New(http.StatusNotFound, "broadcast not found")
		}
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to get broadcast")
		}
		return &getBroadcastOutput{Body: broadcastToResponse(broadcast)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "cancelBroadcast",
		Method:        http.MethodPost,
		Path:          "/api/v1/broadcasts/{id}/cancel",
		Summary:       "Cancel a broadcast",
		DefaultStatus: http.StatusOK,
	}, func(ctx context.Context, input *cancelBroadcastInput) (*cancelBroadcastOutput, error) {
		projectID, err := projectIDOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		broadcastID, valid := parseUUID(input.ID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "broadcast not found")
		}
		broadcast, err := deps.Queries.CancelBroadcast(ctx, store.CancelBroadcastParams{ID: broadcastID, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			broadcast, err = deps.Queries.GetBroadcastByID(ctx, store.GetBroadcastByIDParams{ID: broadcastID, ProjectID: projectID})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, problem.New(http.StatusNotFound, "broadcast not found")
			}
		}
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to cancel broadcast")
		}
		return &cancelBroadcastOutput{Status: http.StatusOK, Body: broadcastToResponse(broadcast)}, nil
	})
}
