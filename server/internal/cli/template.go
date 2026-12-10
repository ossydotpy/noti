package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/ossydotpy/noti/server/internal/store"
)

func resourceTextValue(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func canonicalResourceJSON(raw []byte) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func latestResourceTemplates(rows []store.Template) []store.Template {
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

type templateJSONRow struct {
	Name    string `json:"name"`
	Channel string `json:"channel"`
	Version int32  `json:"version"`
}

func NewTemplateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "template",
		Short: "Manage message templates",
		Long:  "Push and list project message templates from YAML files.",
	}
	cmd.AddCommand(newTemplatePushCmd())
	cmd.AddCommand(newTemplateListCmd())
	return cmd
}

func newTemplatePushCmd() *cobra.Command {
	var projectSlug string
	var filePath string
	cmd := &cobra.Command{
		Use:   "push",
		Short: "Push a template from a YAML file",
		Long:  "Create or update a template from a YAML file with name, channel, content, and optional description and variables. Identical pushes are unchanged, changed content creates a new version, and description-only changes do not bump the version.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTemplatePush(cmd, projectSlug, filePath)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().StringVar(&filePath, "file", "", "Path to the template YAML file")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newTemplateListCmd() *cobra.Command {
	var projectSlug string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List templates for a project",
		Long:  "List the latest version of each template in a project by slug.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTemplateList(cmd, projectSlug, asJSON)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print templates as a JSON array")
	_ = cmd.MarkFlagRequired("project")
	return cmd
}

type templatePushFile struct {
	Name        string         `yaml:"name"`
	Channel     string         `yaml:"channel"`
	Description *string        `yaml:"description"`
	Content     map[string]any `yaml:"content"`
	Variables   map[string]any `yaml:"variables"`
}

func templateDescriptionText(description *string) pgtype.Text {
	if description == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *description, Valid: true}
}

func validateTemplatePushFile(path string, parsed templatePushFile) error {
	if parsed.Name == "" {
		return fmt.Errorf("template file %q: name is required", path)
	}
	if parsed.Channel != "push" && parsed.Channel != "sms" && parsed.Channel != "*" {
		return fmt.Errorf("template %q: invalid channel %q: must be one of push, sms, *", parsed.Name, parsed.Channel)
	}
	if parsed.Content == nil {
		return fmt.Errorf("template %q: content is required", parsed.Name)
	}
	allowedKeys := map[string]bool{"title": true, "body": true, "data_payload": true, "image_url": true}
	unsupported := []string{}
	for key := range parsed.Content {
		if !allowedKeys[key] {
			unsupported = append(unsupported, key)
		}
	}
	sort.Strings(unsupported)
	if len(unsupported) > 0 {
		return fmt.Errorf("template %q: unsupported content key(s): %s", parsed.Name, strings.Join(unsupported, ", "))
	}
	bodyValue, bodyPresent := parsed.Content["body"]
	if !bodyPresent {
		return fmt.Errorf("template %q: content.body is required", parsed.Name)
	}
	if _, isString := bodyValue.(string); !isString {
		return fmt.Errorf("template %q: content.body must be a string", parsed.Name)
	}
	for _, key := range []string{"title", "image_url"} {
		if value, present := parsed.Content[key]; present {
			if _, isString := value.(string); !isString {
				return fmt.Errorf("template %q: content.%s must be a string", parsed.Name, key)
			}
		}
	}
	if value, present := parsed.Content["data_payload"]; present {
		if _, isMap := value.(map[string]any); !isMap {
			return fmt.Errorf("template %q: content.data_payload must be a map", parsed.Name)
		}
	}
	return nil
}

func runTemplatePush(cmd *cobra.Command, projectSlug string, filePath string) error {
	rawFile, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read template file %q: %w", filePath, err)
	}
	var parsed templatePushFile
	if err := yaml.Unmarshal(rawFile, &parsed); err != nil {
		return fmt.Errorf("parse template file %q: %w", filePath, err)
	}
	if err := validateTemplatePushFile(filePath, parsed); err != nil {
		return err
	}
	if parsed.Variables == nil {
		parsed.Variables = map[string]any{}
	}
	contentJSON, err := json.Marshal(parsed.Content)
	if err != nil {
		return fmt.Errorf("encode template %q content: %w", parsed.Name, err)
	}
	variablesJSON, err := json.Marshal(parsed.Variables)
	if err != nil {
		return fmt.Errorf("encode template %q variables: %w", parsed.Name, err)
	}
	description := templateDescriptionText(parsed.Description)
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	existingRows, err := queries.ListTemplatesByProject(cmd.Context(), project.ID)
	if err != nil {
		return fmt.Errorf("list templates in project %q: %w", projectSlug, err)
	}
	var latest *store.Template
	for index := range existingRows {
		if existingRows[index].Name == parsed.Name {
			latest = &existingRows[index]
			break
		}
	}
	if latest == nil {
		created, err := queries.CreateTemplate(cmd.Context(), store.CreateTemplateParams{
			ProjectID:   project.ID,
			Name:        parsed.Name,
			Channel:     parsed.Channel,
			Description: description,
			Content:     contentJSON,
			Variables:   variablesJSON,
		})
		if err != nil {
			return fmt.Errorf("create template %q in project %q: %w", parsed.Name, projectSlug, err)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "created template %s v%d\n", parsed.Name, created.Version)
		return err
	}
	existingContent, err := canonicalResourceJSON(latest.Content)
	if err != nil {
		return fmt.Errorf("parse stored content for template %q: %w", parsed.Name, err)
	}
	newContent, err := canonicalResourceJSON(contentJSON)
	if err != nil {
		return fmt.Errorf("encode template %q content: %w", parsed.Name, err)
	}
	existingVariables, err := canonicalResourceJSON(latest.Variables)
	if err != nil {
		return fmt.Errorf("parse stored variables for template %q: %w", parsed.Name, err)
	}
	newVariables, err := canonicalResourceJSON(variablesJSON)
	if err != nil {
		return fmt.Errorf("encode template %q variables: %w", parsed.Name, err)
	}
	if latest.Channel != parsed.Channel || existingContent != newContent || existingVariables != newVariables {
		updated, err := queries.UpdateTemplateVersioned(cmd.Context(), store.UpdateTemplateVersionedParams{
			Channel:     parsed.Channel,
			Description: description,
			Content:     contentJSON,
			Variables:   variablesJSON,
			ID:          latest.ID,
			ProjectID:   project.ID,
		})
		if err != nil {
			return fmt.Errorf("update template %q in project %q: %w", parsed.Name, projectSlug, err)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "updated template %s v%d\n", parsed.Name, updated.Version)
		return err
	}
	newDescription := ""
	if parsed.Description != nil {
		newDescription = *parsed.Description
	}
	if resourceTextValue(latest.Description) != newDescription {
		updated, err := queries.UpdateTemplateDescription(cmd.Context(), store.UpdateTemplateDescriptionParams{
			ID:          latest.ID,
			ProjectID:   project.ID,
			Description: description,
		})
		if err != nil {
			return fmt.Errorf("update description for template %q in project %q: %w", parsed.Name, projectSlug, err)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "updated template %s v%d (description only)\n", parsed.Name, updated.Version)
		return err
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "template %s v%d unchanged\n", parsed.Name, latest.Version)
	return err
}

func runTemplateList(cmd *cobra.Command, projectSlug string, asJSON bool) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	templateRows, err := queries.ListTemplatesByProject(cmd.Context(), project.ID)
	if err != nil {
		return fmt.Errorf("list templates in project %q: %w", projectSlug, err)
	}
	latest := latestResourceTemplates(templateRows)
	if asJSON {
		rows := []templateJSONRow{}
		for _, templateRow := range latest {
			rows = append(rows, templateJSONRow{
				Name:    templateRow.Name,
				Channel: templateRow.Channel,
				Version: templateRow.Version,
			})
		}
		return writeResourceJSON(cmd.OutOrStdout(), rows)
	}
	rows := [][]string{}
	for _, templateRow := range latest {
		rows = append(rows, []string{
			templateRow.Name,
			templateRow.Channel,
			strconv.FormatInt(int64(templateRow.Version), 10),
		})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"NAME", "CHANNEL", "VERSION"}, rows)
}
