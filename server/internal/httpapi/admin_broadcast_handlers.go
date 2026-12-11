package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

type adminCreateBroadcastInput struct {
	Slug string `path:"slug"`
	Body BroadcastRequestBody
}

type adminCreateBroadcastOutput struct {
	Status int
	Body   AdminBroadcastResponse
}

type adminBroadcastListInput struct {
	Slug   string `path:"slug"`
	Limit  string `query:"limit"`
	Cursor string `query:"cursor"`
}

type adminBroadcastListBody struct {
	Data       []AdminBroadcastResponse `json:"data"`
	NextCursor *string                  `json:"next_cursor"`
}

type adminBroadcastListOutput struct {
	Body adminBroadcastListBody
}

type adminBroadcastDetailInput struct {
	Slug string `path:"slug"`
	ID   string `path:"id"`
}

type adminBroadcastDetailOutput struct {
	Body AdminBroadcastResponse
}

type adminCancelBroadcastInput struct {
	Slug string `path:"slug"`
	ID   string `path:"id"`
}

type adminCancelBroadcastOutput struct {
	Status int
	Body   AdminBroadcastResponse
}

type AdminBroadcastResponse struct {
	BroadcastResponse
	AdminKeyName *string `json:"admin_key_name"`
}

func adminBroadcastToResponse(broadcast store.Broadcast, adminKeyName *string) AdminBroadcastResponse {
	return AdminBroadcastResponse{
		BroadcastResponse: broadcastToResponse(broadcast),
		AdminKeyName:      adminKeyName,
	}
}

func registerAdminBroadcastHandlers(sendAPI huma.API, readAPI huma.API, deps RouterDeps) {
	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminCreateBroadcast",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/broadcasts",
		Summary:       "Broadcast a notification to all subscribers",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *adminCreateBroadcastInput) (*adminCreateBroadcastOutput, error) {
		identity, err := adminIdentityOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		name := identity.Name
		status, rawBody, err := createBroadcastOperation(ctx, deps, project.ID, sendActor{AdminKeyID: identity.KeyID}, input.Body, func(broadcast store.Broadcast) ([]byte, error) {
			return json.Marshal(adminBroadcastToResponse(broadcast, &name))
		})
		if err != nil {
			return nil, sendProblem(err, "failed to create broadcast")
		}
		var response AdminBroadcastResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &adminCreateBroadcastOutput{Status: status, Body: response}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminListBroadcasts",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/broadcasts",
		Summary:     "List broadcasts in a project",
	}, func(ctx context.Context, input *adminBroadcastListInput) (*adminBroadcastListOutput, error) {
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
		params := store.ListAdminBroadcastsCursorParams{
			ProjectID:  project.ID,
			LimitCount: int32(limit + 1),
		}
		if input.Cursor != "" {
			cursor, valid := decodeBroadcastCursor(input.Cursor)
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
		rows, err := deps.Queries.ListAdminBroadcastsCursor(ctx, params)
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list broadcasts")
		}
		data := make([]AdminBroadcastResponse, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeBroadcastCursorAt(rows[limit-1].Broadcast.CreatedAt.Time, rows[limit-1].Broadcast.ID.String())
				nextCursor = &encoded
				break
			}
			data = append(data, adminBroadcastToResponse(row.Broadcast, textToPtr(row.AdminKeyName)))
		}
		return &adminBroadcastListOutput{Body: adminBroadcastListBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminGetBroadcast",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/broadcasts/{id}",
		Summary:     "Get a broadcast",
	}, func(ctx context.Context, input *adminBroadcastDetailInput) (*adminBroadcastDetailOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		broadcast, err := adminBroadcastByID(ctx, deps, project.ID, input.ID)
		if err != nil {
			return nil, err
		}
		return &adminBroadcastDetailOutput{Body: broadcast}, nil
	})

	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminCancelBroadcast",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/broadcasts/{id}/cancel",
		Summary:       "Cancel a broadcast",
		DefaultStatus: http.StatusOK,
	}, func(ctx context.Context, input *adminCancelBroadcastInput) (*adminCancelBroadcastOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		broadcastID, valid := parseUUID(input.ID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "broadcast not found")
		}
		if _, err := deps.Queries.CancelBroadcast(ctx, store.CancelBroadcastParams{ID: broadcastID, ProjectID: project.ID}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, problem.New(http.StatusInternalServerError, "failed to cancel broadcast")
		}
		broadcast, err := adminBroadcastByID(ctx, deps, project.ID, input.ID)
		if err != nil {
			return nil, err
		}
		return &adminCancelBroadcastOutput{Status: http.StatusOK, Body: broadcast}, nil
	})
}

func adminBroadcastByID(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, id string) (AdminBroadcastResponse, error) {
	broadcastID, valid := parseUUID(id)
	if !valid {
		return AdminBroadcastResponse{}, problem.New(http.StatusNotFound, "broadcast not found")
	}
	row, err := deps.Queries.GetAdminBroadcastByID(ctx, store.GetAdminBroadcastByIDParams{ID: broadcastID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminBroadcastResponse{}, problem.New(http.StatusNotFound, "broadcast not found")
	}
	if err != nil {
		return AdminBroadcastResponse{}, problem.New(http.StatusInternalServerError, "failed to get broadcast")
	}
	return adminBroadcastToResponse(row.Broadcast, textToPtr(row.AdminKeyName)), nil
}
