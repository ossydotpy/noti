package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/controlplane"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type loginInput struct {
	Body struct {
		APIKey string `json:"api_key"`
	}
}

type loginOutput struct {
	Status    int
	SetCookie string `header:"Set-Cookie"`
	Body      SessionResponse
}

type logoutOutput struct {
	Status    int
	SetCookie string `header:"Set-Cookie"`
}

type whoamiOutput struct {
	Body WhoamiResponse
}

func registerAdminSessionHandlers(publicAPI huma.API, adminAPI huma.API, deps RouterDeps, sessions *controlplane.SessionService) {
	huma.Register(publicAPI, huma.Operation{
		OperationID: "adminLogin",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/session/login",
		Summary:     "Log in to the control plane with an admin key",
	}, func(ctx context.Context, input *loginInput) (*loginOutput, error) {
		rawKey := input.Body.APIKey
		if rawKey == "" || !strings.HasPrefix(rawKey, apikey.AdminPrefix) {
			return nil, newProblem(http.StatusUnauthorized, "invalid admin key")
		}
		row, err := deps.Queries.GetAdminKeyByHash(ctx, apikey.Hash(rawKey))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusUnauthorized, "invalid admin key")
		}
		if err != nil {
			return nil, newProblem(http.StatusServiceUnavailable, "database is not ready")
		}
		now := time.Now().UTC()
		var revokedAt *time.Time
		if row.RevokedAt.Valid {
			revokedAt = &row.RevokedAt.Time
		}
		var expiresAt *time.Time
		if row.ExpiresAt.Valid {
			expiresAt = &row.ExpiresAt.Time
		}
		switch lifecycle.APIKeyStateFor(revokedAt, expiresAt, now) {
		case lifecycle.APIKeyRevoked:
			return nil, newProblem(http.StatusUnauthorized, "admin key revoked")
		case lifecycle.APIKeyExpired:
			return nil, newProblem(http.StatusUnauthorized, "admin key expired")
		}
		_ = deps.Queries.TouchAdminKeyLastUsed(ctx, store.TouchAdminKeyLastUsedParams{
			ID: row.ID,
			At: pgtype.Timestamptz{Time: now, Valid: true},
		})
		session, token, err := sessions.Issue(row.ID, row.Name, row.KeyPrefix, row.Scope)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to create admin session")
		}
		return &loginOutput{
			Status:    http.StatusOK,
			SetCookie: sessionCookieString(token, session.ExpiresAt, deps.IsDev),
			Body: SessionResponse{
				Name:      session.Name,
				Prefix:    session.Prefix,
				Scope:     session.Scope,
				ExpiresAt: session.ExpiresAt,
				CSRFToken: session.CSRFToken,
			},
		}, nil
	})

	huma.Register(adminAPI, huma.Operation{
		OperationID: "adminLogout",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/session/logout",
		Summary:     "Log out of the control plane",
	}, func(ctx context.Context, input *struct{}) (*logoutOutput, error) {
		return &logoutOutput{
			Status:    http.StatusNoContent,
			SetCookie: clearSessionCookieString(deps.IsDev),
		}, nil
	})

	huma.Register(adminAPI, huma.Operation{
		OperationID: "adminWhoami",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/session/whoami",
		Summary:     "Return the current admin identity",
	}, func(ctx context.Context, input *struct{}) (*whoamiOutput, error) {
		identity, err := adminIdentityOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		response := WhoamiResponse{
			Name:      identity.Name,
			Prefix:    identity.Prefix,
			Scope:     identity.Scope,
			ExpiresAt: identity.ExpiresAt,
		}
		if identity.ViaCookie {
			csrfToken := identity.CSRFToken
			response.CSRFToken = &csrfToken
		}
		return &whoamiOutput{Body: response}, nil
	})
}

func validationProblemFromFields(fields controlplane.FieldErrors) error {
	return newValidationProblem(map[string]string(fields))
}

func adminProjectBySlug(ctx context.Context, deps RouterDeps, slug string) (store.Project, error) {
	project, err := deps.Queries.GetProjectBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Project{}, newProblem(http.StatusNotFound, "project not found")
	}
	if err != nil {
		return store.Project{}, newProblem(http.StatusInternalServerError, "failed to get project")
	}
	return project, nil
}

type listProjectsOutput struct {
	Body struct {
		Data []ProjectResponse `json:"data"`
	}
}

type createProjectInput struct {
	Body struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	}
}

type projectOutput struct {
	Status int
	Body   ProjectResponse
}

type getProjectInput struct {
	Slug string `path:"slug"`
}

type updateProjectInput struct {
	Slug string `path:"slug"`
	Body struct {
		Name string `json:"name"`
	}
}

type listProvidersOutput struct {
	Body struct {
		Data []ProviderResponse `json:"data"`
	}
}

type projectSlugInput struct {
	Slug string `path:"slug"`
}

type providerWriteBody struct {
	Type          string            `json:"type,omitempty"`
	Name          string            `json:"name,omitempty"`
	Priority      int32             `json:"priority,omitempty"`
	IsActive      *bool             `json:"is_active,omitempty"`
	Config        any               `json:"config,omitempty"`
	SecretEnvRefs map[string]string `json:"secret_env_refs,omitempty"`
}

type createProviderInput struct {
	Slug string `path:"slug"`
	Body providerWriteBody
}

type providerOutput struct {
	Status int
	Body   ProviderResponse
}

type providerPathInput struct {
	Slug         string `path:"slug"`
	ProviderType string `path:"type"`
	Name         string `path:"name"`
}

type updateProviderInput struct {
	Slug         string `path:"slug"`
	ProviderType string `path:"type"`
	Name         string `path:"name"`
	Body         providerWriteBody
}

type deleteProviderOutput struct {
	Status int
}

type testSendInput struct {
	Slug         string `path:"slug"`
	ProviderType string `path:"type"`
	Name         string `path:"name"`
	Body         struct {
		To    string            `json:"to"`
		Title *string           `json:"title,omitempty"`
		Body  string            `json:"body"`
		Data  map[string]string `json:"data,omitempty"`
	}
}

type testSendOutput struct {
	Body ProviderTestSendResponse
}

type listTemplatesOutput struct {
	Body struct {
		Data []TemplateResponse `json:"data"`
	}
}

type templateNameInput struct {
	Slug string `path:"slug"`
	Name string `path:"name"`
}

type templateOutput struct {
	Status int
	Body   TemplateResponse
}

type putTemplateInput struct {
	Slug string `path:"slug"`
	Name string `path:"name"`
	Body struct {
		Channel     string         `json:"channel"`
		Description *string        `json:"description,omitempty"`
		Content     map[string]any `json:"content"`
		Variables   map[string]any `json:"variables,omitempty"`
	}
}

type listTopicsOutput struct {
	Body struct {
		Data []TopicResponse `json:"data"`
	}
}

type createTopicInput struct {
	Slug string `path:"slug"`
	Body struct {
		Name        string  `json:"name"`
		Slug        *string `json:"slug,omitempty"`
		Description *string `json:"description,omitempty"`
	}
}

type topicOutput struct {
	Status int
	Body   TopicResponse
}

type updateTopicInput struct {
	Slug  string `path:"slug"`
	Topic string `path:"topic"`
	Body  struct {
		Name        *string `json:"name,omitempty"`
		Description *string `json:"description,omitempty"`
	}
}

type listProjectAPIKeysOutput struct {
	Body struct {
		Data []ProjectAPIKeyResponse `json:"data"`
	}
}

type createProjectAPIKeyInput struct {
	Slug string `path:"slug"`
	Body struct {
		Name          string `json:"name"`
		ExpiresInDays *int   `json:"expires_in_days,omitempty"`
	}
}

type createProjectAPIKeyOutput struct {
	Status int
	Body   CreateProjectAPIKeyResponse
}

type deleteProjectAPIKeyInput struct {
	Slug   string `path:"slug"`
	Prefix string `path:"prefix"`
}

type deleteOutput struct {
	Status int
}

type instanceHealthOutput struct {
	Body InstanceHealthResponse
}

type providerTypesOutput struct {
	Body ProviderTypesResponse
}

func providerConfigRaw(config any) json.RawMessage {
	if config == nil {
		return json.RawMessage("{}")
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return json.RawMessage("{}")
	}
	return json.RawMessage(raw)
}

func registerAdminResourceHandlers(api huma.API, deps RouterDeps) {
	huma.Register(api, huma.Operation{
		OperationID: "listAdminProjects",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects",
		Summary:     "List projects",
	}, func(ctx context.Context, input *struct{}) (*listProjectsOutput, error) {
		rows, err := deps.Queries.ListProjects(ctx)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list projects")
		}
		data := make([]ProjectResponse, 0, len(rows))
		for _, row := range rows {
			data = append(data, projectToResponse(row))
		}
		output := &listProjectsOutput{}
		output.Body.Data = data
		return output, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createAdminProject",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/projects",
		Summary:     "Create a project",
	}, func(ctx context.Context, input *createProjectInput) (*projectOutput, error) {
		fields := controlplane.ValidateProject(input.Body.Slug, input.Body.Name)
		if !fields.Empty() {
			return nil, validationProblemFromFields(fields)
		}
		if _, err := deps.Queries.GetProjectBySlug(ctx, input.Body.Slug); err == nil {
			return nil, newProblem(http.StatusConflict, fmt.Sprintf("project with slug %q already exists", input.Body.Slug))
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusInternalServerError, "failed to check project")
		}
		project, err := deps.Queries.CreateProject(ctx, store.CreateProjectParams{Name: input.Body.Name, Slug: input.Body.Slug})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to create project")
		}
		return &projectOutput{Status: http.StatusCreated, Body: projectToResponse(project)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getAdminProject",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}",
		Summary:     "Get a project",
	}, func(ctx context.Context, input *getProjectInput) (*projectOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		return &projectOutput{Status: http.StatusOK, Body: projectToResponse(project)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "updateAdminProject",
		Method:      http.MethodPatch,
		Path:        "/api/v1/admin/projects/{slug}",
		Summary:     "Update a project display name",
	}, func(ctx context.Context, input *updateProjectInput) (*projectOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := controlplane.FieldErrors{}
		if input.Body.Name == "" {
			fields.Add("name", "name is required")
		}
		if !fields.Empty() {
			return nil, validationProblemFromFields(fields)
		}
		updated, err := deps.Queries.UpdateProjectName(ctx, store.UpdateProjectNameParams{Name: input.Body.Name, ID: project.ID})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to update project")
		}
		return &projectOutput{Status: http.StatusOK, Body: projectToResponse(updated)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listAdminProviders",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/providers",
		Summary:     "List providers in a project",
	}, func(ctx context.Context, input *projectSlugInput) (*listProvidersOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		rows, err := deps.Queries.ListProvidersByProject(ctx, project.ID)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list providers")
		}
		data := make([]ProviderResponse, 0, len(rows))
		for _, row := range rows {
			data = append(data, providerToResponse(row))
		}
		output := &listProvidersOutput{}
		output.Body.Data = data
		return output, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createAdminProvider",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/projects/{slug}/providers",
		Summary:     "Create a provider in a project",
	}, func(ctx context.Context, input *createProviderInput) (*providerOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := controlplane.FieldErrors{}
		if input.Body.Name == "" {
			fields.Add("name", "name is required")
		}
		validation := controlplane.ValidateProviderWrite(deps.Registry, input.Body.Type, providerConfigRaw(input.Body.Config), input.Body.SecretEnvRefs)
		for field, message := range validation.Fields {
			fields.Add(field, message)
		}
		if !fields.Empty() {
			return nil, validationProblemFromFields(fields)
		}
		if _, err := deps.Queries.GetProviderByNaturalKey(ctx, store.GetProviderByNaturalKeyParams{ProjectID: project.ID, ProviderType: input.Body.Type, Name: input.Body.Name}); err == nil {
			return nil, newProblem(http.StatusConflict, fmt.Sprintf("provider %s/%s already exists in project %s", input.Body.Type, input.Body.Name, input.Slug))
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusInternalServerError, "failed to check provider")
		}
		isActive := true
		if input.Body.IsActive != nil {
			isActive = *input.Body.IsActive
		}
		row, err := deps.Queries.CreateProvider(ctx, store.CreateProviderParams{
			ProjectID:     project.ID,
			ProviderType:  input.Body.Type,
			Name:          input.Body.Name,
			Channel:       validation.Channel,
			Priority:      input.Body.Priority,
			IsActive:      isActive,
			Config:        validation.ConfigJSON,
			SecretEnvRefs: validation.SecretRefsJSON,
		})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to create provider")
		}
		return &providerOutput{Status: http.StatusCreated, Body: providerToResponse(row)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "updateAdminProvider",
		Method:      http.MethodPut,
		Path:        "/api/v1/admin/projects/{slug}/providers/{type}/{name}",
		Summary:     "Update a provider in a project",
	}, func(ctx context.Context, input *updateProviderInput) (*providerOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		existing, err := deps.Queries.GetProviderByNaturalKey(ctx, store.GetProviderByNaturalKeyParams{ProjectID: project.ID, ProviderType: input.ProviderType, Name: input.Name})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "provider not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get provider")
		}
		validation := controlplane.ValidateProviderWrite(deps.Registry, input.ProviderType, providerConfigRaw(input.Body.Config), input.Body.SecretEnvRefs)
		if !validation.Fields.Empty() {
			return nil, validationProblemFromFields(validation.Fields)
		}
		isActive := existing.IsActive
		if input.Body.IsActive != nil {
			isActive = *input.Body.IsActive
		}
		updated, err := deps.Queries.UpdateProviderByNaturalKey(ctx, store.UpdateProviderByNaturalKeyParams{
			Channel:       validation.Channel,
			Priority:      input.Body.Priority,
			IsActive:      isActive,
			Config:        validation.ConfigJSON,
			SecretEnvRefs: validation.SecretRefsJSON,
			ProjectID:     project.ID,
			ProviderType:  input.ProviderType,
			Name:          input.Name,
		})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to update provider")
		}
		return &providerOutput{Status: http.StatusOK, Body: providerToResponse(updated)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "deleteAdminProvider",
		Method:      http.MethodDelete,
		Path:        "/api/v1/admin/projects/{slug}/providers/{type}/{name}",
		Summary:     "Delete a provider from a project",
	}, func(ctx context.Context, input *providerPathInput) (*deleteProviderOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		rows, err := deps.Queries.DeleteProvider(ctx, store.DeleteProviderParams{ProjectID: project.ID, ProviderType: input.ProviderType, Name: input.Name})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to delete provider")
		}
		if rows == 0 {
			return nil, newProblem(http.StatusNotFound, "provider not found")
		}
		return &deleteProviderOutput{Status: http.StatusNoContent}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "testSendAdminProvider",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/projects/{slug}/providers/{type}/{name}/test-send",
		Summary:     "Send a test message through a provider",
	}, func(ctx context.Context, input *testSendInput) (*testSendOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		row, err := deps.Queries.GetProviderByNaturalKey(ctx, store.GetProviderByNaturalKeyParams{ProjectID: project.ID, ProviderType: input.ProviderType, Name: input.Name})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "provider not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get provider")
		}
		fields := controlplane.FieldErrors{}
		if input.Body.To == "" {
			fields.Add("to", "to is required")
		}
		if input.Body.Body == "" {
			fields.Add("body", "body is required")
		}
		if !fields.Empty() {
			return nil, validationProblemFromFields(fields)
		}
		implementation, ok := deps.Registry.Get(row.ProviderType)
		if !ok {
			fields.Add("type", fmt.Sprintf("unknown provider type %q", row.ProviderType))
			return nil, validationProblemFromFields(fields)
		}
		secrets, err := providers.ResolveSecrets(json.RawMessage(row.SecretEnvRefs))
		if err != nil {
			fields.Add("secret_env_refs", err.Error())
			return nil, validationProblemFromFields(fields)
		}
		title := ""
		if input.Body.Title != nil {
			title = *input.Body.Title
		}
		result, sendErr := implementation.Send(ctx, providers.Message{
			Channel: row.Channel,
			To:      input.Body.To,
			Title:   title,
			Body:    input.Body.Body,
			Data:    input.Body.Data,
		}, json.RawMessage(row.Config), secrets)
		if sendErr != nil {
			if result.Status == "" {
				result.Status = lifecycle.DeliveryFailed
			}
			if result.ErrorMessage == "" {
				result.ErrorMessage = sendErr.Error()
			}
		}
		if result.Status == "" {
			result.Status = lifecycle.DeliverySent
		}
		return &testSendOutput{Body: ProviderTestSendResponse{
			Status:       string(result.Status),
			ExternalID:   result.ExternalID,
			ErrorCode:    result.ErrorCode,
			ErrorMessage: result.ErrorMessage,
		}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listAdminTemplates",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/templates",
		Summary:     "List templates in a project",
	}, func(ctx context.Context, input *projectSlugInput) (*listTemplatesOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		rows, err := deps.Queries.ListTemplatesByProject(ctx, project.ID)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list templates")
		}
		data := []TemplateResponse{}
		for _, row := range controlplane.LatestTemplates(rows) {
			data = append(data, templateToResponse(row))
		}
		output := &listTemplatesOutput{}
		output.Body.Data = data
		return output, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getAdminTemplate",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/templates/{name}",
		Summary:     "Get a template in a project",
	}, func(ctx context.Context, input *templateNameInput) (*templateOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		row, err := deps.Queries.GetLatestTemplateByName(ctx, store.GetLatestTemplateByNameParams{Name: input.Name, ProjectID: project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "template not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get template")
		}
		return &templateOutput{Status: http.StatusOK, Body: templateToResponse(row)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "putAdminTemplate",
		Method:      http.MethodPut,
		Path:        "/api/v1/admin/projects/{slug}/templates/{name}",
		Summary:     "Create or update a template in a project",
	}, func(ctx context.Context, input *putTemplateInput) (*templateOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := controlplane.ValidateTemplate(input.Name, input.Body.Channel, input.Body.Content)
		if !fields.Empty() {
			return nil, validationProblemFromFields(fields)
		}
		row, action, err := controlplane.UpsertTemplate(ctx, deps.Queries, project.ID, input.Name, input.Body.Channel, input.Body.Description, input.Body.Content, input.Body.Variables)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to upsert template")
		}
		status := http.StatusOK
		if action == controlplane.TemplateCreated {
			status = http.StatusCreated
		}
		return &templateOutput{Status: status, Body: templateToResponse(row)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listAdminTopics",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/topics",
		Summary:     "List topics in a project",
	}, func(ctx context.Context, input *projectSlugInput) (*listTopicsOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		rows, err := deps.Queries.ListTopicsByProject(ctx, project.ID)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list topics")
		}
		data := make([]TopicResponse, 0, len(rows))
		for _, row := range rows {
			data = append(data, topicToResponse(row))
		}
		output := &listTopicsOutput{}
		output.Body.Data = data
		return output, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createAdminTopic",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/projects/{slug}/topics",
		Summary:     "Create a topic in a project",
	}, func(ctx context.Context, input *createTopicInput) (*topicOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		slugValue := ""
		if input.Body.Slug != nil {
			slugValue = *input.Body.Slug
		}
		topicSlug, fields := controlplane.ResolveTopicSlug(input.Body.Name, slugValue)
		if !fields.Empty() {
			return nil, validationProblemFromFields(fields)
		}
		if _, err := deps.Queries.GetTopicByNaturalKey(ctx, store.GetTopicByNaturalKeyParams{ProjectID: project.ID, Slug: topicSlug}); err == nil {
			return nil, newProblem(http.StatusConflict, fmt.Sprintf("topic with slug %q already exists in project %q", topicSlug, input.Slug))
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusInternalServerError, "failed to check topic")
		}
		description := pgtype.Text{}
		if input.Body.Description != nil {
			description = pgtype.Text{String: *input.Body.Description, Valid: true}
		}
		row, err := deps.Queries.CreateTopic(ctx, store.CreateTopicParams{
			ProjectID:   project.ID,
			Slug:        topicSlug,
			Name:        input.Body.Name,
			Description: description,
		})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to create topic")
		}
		return &topicOutput{Status: http.StatusCreated, Body: topicToResponse(row)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "updateAdminTopic",
		Method:      http.MethodPatch,
		Path:        "/api/v1/admin/projects/{slug}/topics/{topic}",
		Summary:     "Update a topic in a project",
	}, func(ctx context.Context, input *updateTopicInput) (*topicOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		existing, err := deps.Queries.GetTopicByNaturalKey(ctx, store.GetTopicByNaturalKeyParams{ProjectID: project.ID, Slug: input.Topic})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "topic not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get topic")
		}
		topicName := existing.Name
		if input.Body.Name != nil && *input.Body.Name != "" {
			topicName = *input.Body.Name
		}
		description := pgtype.Text{}
		if input.Body.Description != nil {
			description = pgtype.Text{String: *input.Body.Description, Valid: true}
		}
		row, err := deps.Queries.UpdateTopic(ctx, store.UpdateTopicParams{
			Name:        topicName,
			Description: description,
			ProjectID:   project.ID,
			Slug:        input.Topic,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "topic not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to update topic")
		}
		return &topicOutput{Status: http.StatusOK, Body: topicToResponse(row)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listAdminProjectAPIKeys",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/api-keys",
		Summary:     "List project API keys",
	}, func(ctx context.Context, input *projectSlugInput) (*listProjectAPIKeysOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		rows, err := deps.Queries.ListAPIKeysByProject(ctx, project.ID)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list project API keys")
		}
		data := make([]ProjectAPIKeyResponse, 0, len(rows))
		for _, row := range rows {
			data = append(data, projectAPIKeyToResponse(row))
		}
		output := &listProjectAPIKeysOutput{}
		output.Body.Data = data
		return output, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "createAdminProjectAPIKey",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/projects/{slug}/api-keys",
		Summary:     "Create a project API key",
	}, func(ctx context.Context, input *createProjectAPIKeyInput) (*createProjectAPIKeyOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := controlplane.FieldErrors{}
		if input.Body.Name == "" {
			fields.Add("name", "name is required")
		}
		if input.Body.ExpiresInDays != nil && *input.Body.ExpiresInDays <= 0 {
			fields.Add("expires_in_days", "expires_in_days must be greater than 0")
		}
		if !fields.Empty() {
			return nil, validationProblemFromFields(fields)
		}
		rawKey, keyHash, keyPrefix, err := apikey.Generate()
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to generate project API key")
		}
		var expiresAt pgtype.Timestamptz
		if input.Body.ExpiresInDays != nil {
			expiresAt = pgtype.Timestamptz{Time: time.Now().UTC().AddDate(0, 0, *input.Body.ExpiresInDays), Valid: true}
		}
		row, err := deps.Queries.CreateAPIKey(ctx, store.CreateAPIKeyParams{
			ProjectID: project.ID,
			KeyHash:   keyHash,
			KeyPrefix: keyPrefix,
			Name:      input.Body.Name,
			ExpiresAt: expiresAt,
			RevokedAt: pgtype.Timestamptz{},
		})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to create project API key")
		}
		return &createProjectAPIKeyOutput{
			Status: http.StatusCreated,
			Body: CreateProjectAPIKeyResponse{
				ProjectAPIKeyResponse: projectAPIKeyToResponse(row),
				APIKey:                rawKey,
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "deleteAdminProjectAPIKey",
		Method:      http.MethodDelete,
		Path:        "/api/v1/admin/projects/{slug}/api-keys/{prefix}",
		Summary:     "Revoke a project API key by prefix",
	}, func(ctx context.Context, input *deleteProjectAPIKeyInput) (*deleteOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		matches, err := deps.Queries.ListAPIKeysByPrefix(ctx, store.ListAPIKeysByPrefixParams{ProjectID: project.ID, KeyPrefix: input.Prefix})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to find project API key")
		}
		if len(matches) == 0 {
			return nil, newProblem(http.StatusNotFound, "project API key not found")
		}
		if len(matches) > 1 {
			return nil, newProblem(http.StatusConflict, "prefix matches more than one project API key")
		}
		if _, err := deps.Queries.RevokeAPIKeyByID(ctx, store.RevokeAPIKeyByIDParams{ID: matches[0].ID, ProjectID: project.ID}); err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to revoke project API key")
		}
		return &deleteOutput{Status: http.StatusNoContent}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getAdminInstanceHealth",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/instance/health",
		Summary:     "Get instance status and doctor report",
	}, func(ctx context.Context, input *struct{}) (*instanceHealthOutput, error) {
		status, err := controlplane.BuildStatus(ctx, deps.Pool, "")
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to build instance status")
		}
		return &instanceHealthOutput{Body: InstanceHealthResponse{
			Status: status,
			Doctor: controlplane.BuildDoctor(ctx, deps.Pool),
		}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listAdminProviderTypes",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/provider-types",
		Summary:     "List provider types with their config schemas",
	}, func(ctx context.Context, input *struct{}) (*providerTypesOutput, error) {
		registry := deps.Registry
		if registry == nil {
			registry = providers.Bundled()
		}
		return &providerTypesOutput{Body: ProviderTypesResponse{Data: controlplane.ProviderTypeCatalog(registry)}}, nil
	})
}
