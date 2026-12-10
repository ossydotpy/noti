package controlplane

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/store"
)

type TemplateAction string

const (
	TemplateCreated         TemplateAction = "created"
	TemplateUpdated         TemplateAction = "updated"
	TemplateDescriptionOnly TemplateAction = "description_only"
	TemplateUnchanged       TemplateAction = "unchanged"
)

func TemplateDescriptionText(description *string) pgtype.Text {
	if description == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *description, Valid: true}
}

func TemplateDescriptionString(description *string) string {
	if description == nil {
		return ""
	}
	return *description
}

func StoredTemplateDescription(description pgtype.Text) string {
	if !description.Valid {
		return ""
	}
	return description.String
}

func LatestTemplates(rows []store.Template) []store.Template {
	latest := []store.Template{}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.Name] {
			continue
		}
		seen[row.Name] = true
		latest = append(latest, row)
	}
	return latest
}

func UpsertTemplate(ctx context.Context, queries *store.Queries, projectID pgtype.UUID, name string, channel string, description *string, content map[string]any, variables map[string]any) (store.Template, TemplateAction, error) {
	if variables == nil {
		variables = map[string]any{}
	}
	contentJSON, err := json.Marshal(content)
	if err != nil {
		return store.Template{}, "", fmt.Errorf("encode template %q content: %w", name, err)
	}
	variablesJSON, err := json.Marshal(variables)
	if err != nil {
		return store.Template{}, "", fmt.Errorf("encode template %q variables: %w", name, err)
	}
	descriptionText := TemplateDescriptionText(description)
	latest, err := queries.GetLatestTemplateByName(ctx, store.GetLatestTemplateByNameParams{Name: name, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		created, err := queries.CreateTemplate(ctx, store.CreateTemplateParams{
			ProjectID:   projectID,
			Name:        name,
			Channel:     channel,
			Description: descriptionText,
			Content:     contentJSON,
			Variables:   variablesJSON,
		})
		if err != nil {
			return store.Template{}, "", err
		}
		return created, TemplateCreated, nil
	}
	if err != nil {
		return store.Template{}, "", err
	}
	existingContent, err := CanonicalJSONBytes(latest.Content)
	if err != nil {
		return store.Template{}, "", fmt.Errorf("parse stored content for template %q: %w", name, err)
	}
	newContent, err := CanonicalJSONBytes(contentJSON)
	if err != nil {
		return store.Template{}, "", fmt.Errorf("encode template %q content: %w", name, err)
	}
	existingVariables, err := CanonicalJSONBytes(latest.Variables)
	if err != nil {
		return store.Template{}, "", fmt.Errorf("parse stored variables for template %q: %w", name, err)
	}
	newVariables, err := CanonicalJSONBytes(variablesJSON)
	if err != nil {
		return store.Template{}, "", fmt.Errorf("encode template %q variables: %w", name, err)
	}
	if latest.Channel != channel || string(existingContent) != string(newContent) || string(existingVariables) != string(newVariables) {
		updated, err := queries.UpdateTemplateVersioned(ctx, store.UpdateTemplateVersionedParams{
			Channel:     channel,
			Description: descriptionText,
			Content:     contentJSON,
			Variables:   variablesJSON,
			ID:          latest.ID,
			ProjectID:   projectID,
		})
		if err != nil {
			return store.Template{}, "", err
		}
		return updated, TemplateUpdated, nil
	}
	if StoredTemplateDescription(latest.Description) != TemplateDescriptionString(description) {
		updated, err := queries.UpdateTemplateDescription(ctx, store.UpdateTemplateDescriptionParams{
			ID:          latest.ID,
			ProjectID:   projectID,
			Description: descriptionText,
		})
		if err != nil {
			return store.Template{}, "", err
		}
		return updated, TemplateDescriptionOnly, nil
	}
	return latest, TemplateUnchanged, nil
}
