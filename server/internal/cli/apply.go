package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/ossydotpy/noti/server/internal/config"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type applyFile struct {
	Projects []applyProject `yaml:"projects"`
}

type applyProject struct {
	Slug      string          `yaml:"slug"`
	Name      string          `yaml:"name"`
	Providers []applyProvider `yaml:"providers"`
	Templates []applyTemplate `yaml:"templates"`
	Topics    []applyTopic    `yaml:"topics"`
}

type applyProvider struct {
	Type     string            `yaml:"type"`
	Name     string            `yaml:"name"`
	Priority *int              `yaml:"priority"`
	IsActive *bool             `yaml:"is_active"`
	Config   map[string]any    `yaml:"config"`
	Secrets  map[string]string `yaml:"secrets"`
}

type applyTemplate struct {
	Name        string         `yaml:"name"`
	Channel     string         `yaml:"channel"`
	Description *string        `yaml:"description"`
	Content     map[string]any `yaml:"content"`
	Variables   map[string]any `yaml:"variables"`
}

type applyTopic struct {
	Name        string  `yaml:"name"`
	Slug        string  `yaml:"slug"`
	Description *string `yaml:"description"`
}

type desiredProject struct {
	Slug      string
	Name      string
	Providers []desiredProvider
	Templates []desiredTemplate
	Topics    []desiredTopic
}

type desiredProvider struct {
	Type           string
	Name           string
	Channel        string
	Priority       int32
	IsActive       bool
	ConfigJSON     []byte
	SecretRefsJSON []byte
}

type desiredTemplate struct {
	Name          string
	Channel       string
	Description   *string
	ContentJSON   []byte
	VariablesJSON []byte
}

type desiredTopic struct {
	Name        string
	Slug        string
	Description *string
}

type applyCounts struct {
	created   int
	updated   int
	unchanged int
}

func (c *applyCounts) add(action string) {
	switch action {
	case "created":
		c.created++
	case "updated":
		c.updated++
	case "unchanged":
		c.unchanged++
	}
}

var projectSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
var topicSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
var envRefPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var requiredSecretsByType = map[string][]string{
	"expo":    {"access_token"},
	"fcm":     {"private_key"},
	"apns":    {"auth_key"},
	"arkesel": {"api_key"},
	"hubtel":  {"client_id", "client_secret"},
}

func NewApplyCmd() *cobra.Command {
	var filePath string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Reconcile projects, providers, templates and topics from a YAML file",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runApply(cmd, filePath, dryRun)
		},
	}
	cmd.Flags().StringVarP(&filePath, "file", "f", "", "path to YAML file")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print planned changes without writing")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func runApply(cmd *cobra.Command, filePath string, dryRun bool) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read apply file %s: %w", filePath, err)
	}
	var file applyFile
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(cmd.ErrOrStderr(), "apply file: %v\n", err)
		return fmt.Errorf("apply validation failed with %d error(s)", 1)
	}
	registry := providers.Bundled()
	desired, validationErrors := validateApplyFile(file, registry)
	if len(validationErrors) > 0 {
		for _, validationError := range validationErrors {
			fmt.Fprintln(cmd.ErrOrStderr(), validationError)
		}
		return fmt.Errorf("apply validation failed with %d error(s)", len(validationErrors))
	}
	databaseURL, err := config.DatabaseURL()
	if err != nil {
		return err
	}
	pool, err := openPool(cmd.Context(), databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	counts := applyCounts{}
	ctx := cmd.Context()
	if dryRun {
		queries := store.New(pool)
		for _, project := range desired {
			lines, err := reconcileProject(ctx, queries, project, true, &counts)
			if err != nil {
				return fmt.Errorf("plan project %s: %w", project.Slug, err)
			}
			for _, line := range lines {
				fmt.Fprintln(cmd.OutOrStdout(), line)
			}
		}
		fmt.Fprintf(cmd.OutOrStdout(), "dry-run: %d created, %d updated, %d unchanged (no writes)\n", counts.created, counts.updated, counts.unchanged)
		return nil
	}
	for _, project := range desired {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin apply transaction for project %s: %w", project.Slug, err)
		}
		lines, err := reconcileProject(ctx, store.New(tx), project, false, &counts)
		if err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply project %s: %w", project.Slug, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit apply project %s: %w", project.Slug, err)
		}
		for _, line := range lines {
			fmt.Fprintln(cmd.OutOrStdout(), line)
		}
	}
	fmt.Fprintf(cmd.OutOrStdout(), "apply complete: %d created, %d updated, %d unchanged\n", counts.created, counts.updated, counts.unchanged)
	return nil
}

func validateApplyFile(file applyFile, registry *providers.Registry) ([]desiredProject, []string) {
	validTypes := sortedKeys(requiredSecretsByType)
	validTypesText := strings.Join(validTypes, ", ")
	var validationErrors []string
	desired := []desiredProject{}
	seenProjectSlugs := map[string]bool{}
	for i, project := range file.Projects {
		projectPath := fmt.Sprintf("projects[%d]", i)
		projectDesired := desiredProject{Slug: project.Slug, Name: project.Name}
		if project.Slug == "" {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: slug is required", projectPath))
		} else {
			if !projectSlugPattern.MatchString(project.Slug) {
				validationErrors = append(validationErrors, fmt.Sprintf("%s: invalid slug %q: must match ^[a-z0-9][a-z0-9-]*$", projectPath, project.Slug))
			}
			if seenProjectSlugs[project.Slug] {
				validationErrors = append(validationErrors, fmt.Sprintf("%s: duplicate slug %q", projectPath, project.Slug))
			} else {
				seenProjectSlugs[project.Slug] = true
			}
		}
		if project.Name == "" {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: name is required", projectPath))
		}
		seenProviders := map[string]bool{}
		for j, provider := range project.Providers {
			providerDesired, providerErrors := validateApplyProvider(projectPath, j, provider, registry, validTypesText, seenProviders)
			validationErrors = append(validationErrors, providerErrors...)
			projectDesired.Providers = append(projectDesired.Providers, providerDesired)
		}
		seenTemplates := map[string]bool{}
		for j, template := range project.Templates {
			templateDesired, templateErrors := validateApplyTemplate(projectPath, j, template)
			validationErrors = append(validationErrors, templateErrors...)
			projectDesired.Templates = append(projectDesired.Templates, templateDesired)
			if template.Name != "" {
				if seenTemplates[template.Name] {
					validationErrors = append(validationErrors, fmt.Sprintf("%s.templates[%d]: duplicate name %q", projectPath, j, template.Name))
				} else {
					seenTemplates[template.Name] = true
				}
			}
		}
		seenTopicSlugs := map[string]bool{}
		for j, topic := range project.Topics {
			topicDesired, topicErrors := validateApplyTopic(projectPath, j, topic)
			validationErrors = append(validationErrors, topicErrors...)
			projectDesired.Topics = append(projectDesired.Topics, topicDesired)
			if topicDesired.Slug != "" {
				if seenTopicSlugs[topicDesired.Slug] {
					validationErrors = append(validationErrors, fmt.Sprintf("%s.topics[%d]: duplicate slug %q", projectPath, j, topicDesired.Slug))
				} else {
					seenTopicSlugs[topicDesired.Slug] = true
				}
			}
		}
		desired = append(desired, projectDesired)
	}
	return desired, validationErrors
}

func validateApplyProvider(projectPath string, index int, provider applyProvider, registry *providers.Registry, validTypesText string, seenProviders map[string]bool) (desiredProvider, []string) {
	providerPath := fmt.Sprintf("%s.providers[%d]", projectPath, index)
	if provider.Type != "" && provider.Name != "" {
		providerPath = fmt.Sprintf("%s (%s/%s)", providerPath, provider.Type, provider.Name)
	} else if provider.Type != "" {
		providerPath = fmt.Sprintf("%s (%s)", providerPath, provider.Type)
	}
	var validationErrors []string
	_, typeKnown := registry.Get(provider.Type)
	if provider.Type == "" {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: type is required", providerPath))
	} else if !typeKnown {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: unknown provider type %q; valid types: %s", providerPath, provider.Type, validTypesText))
	}
	if provider.Name == "" {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: name is required", providerPath))
	}
	if provider.Type != "" && provider.Name != "" {
		providerKey := provider.Type + "/" + provider.Name
		if seenProviders[providerKey] {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: duplicate provider %q", providerPath, providerKey))
		} else {
			seenProviders[providerKey] = true
		}
	}
	priority := int32(0)
	if provider.Priority != nil {
		priority = int32(*provider.Priority)
	}
	isActive := true
	if provider.IsActive != nil {
		isActive = *provider.IsActive
	}
	configMap := provider.Config
	if configMap == nil {
		configMap = map[string]any{}
	}
	configJSON, err := canonicalJSON(configMap)
	if err != nil {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: config: cannot encode as JSON: %v", providerPath, err))
		configJSON = []byte("{}")
	}
	channel := ""
	if registered, ok := registry.Get(provider.Type); ok {
		channel = registered.Channel()
		if err := registry.ValidateConfig(provider.Type, configJSON); err != nil {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: invalid config: %v", providerPath, err))
		}
	}
	secretRefs := map[string]string{}
	if typeKnown {
		accepted := requiredSecretsByType[provider.Type]
		acceptedSet := map[string]bool{}
		for _, key := range accepted {
			acceptedSet[key] = true
		}
		acceptedText := strings.Join(accepted, ", ")
		for _, key := range sortedKeys(provider.Secrets) {
			if !acceptedSet[key] {
				validationErrors = append(validationErrors, fmt.Sprintf("%s: unknown secret key %q; accepted keys: %s", providerPath, key, acceptedText))
			}
		}
		var missing []string
		for _, key := range accepted {
			if _, present := provider.Secrets[key]; !present {
				missing = append(missing, key)
			}
		}
		if len(missing) > 0 {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: missing required secrets: %s", providerPath, strings.Join(missing, ", ")))
		}
		for _, key := range accepted {
			rawRef, present := provider.Secrets[key]
			if !present {
				continue
			}
			envName, validRef := parseSecretRef(rawRef)
			if !validRef {
				validationErrors = append(validationErrors, fmt.Sprintf("%s: secret %s: malformed env var reference", providerPath, key))
				continue
			}
			secretRefs[key] = envName
			if os.Getenv(envName) == "" {
				validationErrors = append(validationErrors, fmt.Sprintf("%s: secret env var %s is not set", providerPath, envName))
			}
		}
	}
	secretRefsJSON, err := canonicalJSON(secretRefs)
	if err != nil {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: secrets: cannot encode as JSON: %v", providerPath, err))
		secretRefsJSON = []byte("{}")
	}
	desired := desiredProvider{
		Type:           provider.Type,
		Name:           provider.Name,
		Channel:        channel,
		Priority:       priority,
		IsActive:       isActive,
		ConfigJSON:     configJSON,
		SecretRefsJSON: secretRefsJSON,
	}
	return desired, validationErrors
}

func validateApplyTemplate(projectPath string, index int, template applyTemplate) (desiredTemplate, []string) {
	templatePath := fmt.Sprintf("%s.templates[%d]", projectPath, index)
	if template.Name != "" {
		templatePath = fmt.Sprintf("%s (%s)", templatePath, template.Name)
	}
	var validationErrors []string
	if template.Name == "" {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: name is required", templatePath))
	}
	if template.Channel == "" {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: channel is required", templatePath))
	} else if template.Channel != "push" && template.Channel != "sms" && template.Channel != "*" {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: invalid channel %q: must be one of push, sms, *", templatePath, template.Channel))
	}
	contentJSON := []byte("{}")
	if template.Content == nil {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: content is required", templatePath))
	} else {
		for _, key := range sortedKeys(template.Content) {
			value := template.Content[key]
			switch key {
			case "title", "body", "image_url":
				if _, isString := value.(string); !isString {
					validationErrors = append(validationErrors, fmt.Sprintf("%s: content.%s must be a string", templatePath, key))
				}
			case "data_payload":
				if _, isObject := value.(map[string]any); !isObject {
					validationErrors = append(validationErrors, fmt.Sprintf("%s: content.data_payload must be an object", templatePath))
				}
			default:
				validationErrors = append(validationErrors, fmt.Sprintf("%s: content: unknown key %q", templatePath, key))
			}
		}
		encoded, err := canonicalJSON(template.Content)
		if err != nil {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: content: cannot encode as JSON: %v", templatePath, err))
		} else {
			contentJSON = encoded
		}
	}
	variables := template.Variables
	if variables == nil {
		variables = map[string]any{}
	}
	variablesJSON, err := canonicalJSON(variables)
	if err != nil {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: variables: cannot encode as JSON: %v", templatePath, err))
		variablesJSON = []byte("{}")
	}
	desired := desiredTemplate{
		Name:          template.Name,
		Channel:       template.Channel,
		Description:   template.Description,
		ContentJSON:   contentJSON,
		VariablesJSON: variablesJSON,
	}
	return desired, validationErrors
}

func validateApplyTopic(projectPath string, index int, topic applyTopic) (desiredTopic, []string) {
	topicPath := fmt.Sprintf("%s.topics[%d]", projectPath, index)
	if topic.Name != "" {
		topicPath = fmt.Sprintf("%s (%s)", topicPath, topic.Name)
	}
	var validationErrors []string
	if topic.Name == "" {
		validationErrors = append(validationErrors, fmt.Sprintf("%s: name is required", topicPath))
	}
	slug := ""
	if topic.Slug != "" {
		slug = topic.Slug
		if !topicSlugPattern.MatchString(topic.Slug) {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: invalid slug %q: must match ^[a-z0-9][a-z0-9_-]*$", topicPath, topic.Slug))
		}
	} else if topic.Name != "" {
		slug = slugify(topic.Name)
		if slug == "" {
			validationErrors = append(validationErrors, fmt.Sprintf("%s: name %q produces an empty slug", topicPath, topic.Name))
		}
	}
	desired := desiredTopic{Name: topic.Name, Slug: slug, Description: topic.Description}
	return desired, validationErrors
}

func slugify(name string) string {
	var builder strings.Builder
	inSeparatorRun := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
			inSeparatorRun = false
		} else if !inSeparatorRun {
			builder.WriteByte('-')
			inSeparatorRun = true
		}
	}
	return strings.Trim(builder.String(), "-")
}

func parseSecretRef(raw string) (string, bool) {
	if strings.HasPrefix(raw, "${") {
		if !strings.HasSuffix(raw, "}") {
			return "", false
		}
		inner := raw[2 : len(raw)-1]
		if !envRefPattern.MatchString(inner) {
			return "", false
		}
		return inner, true
	}
	if !envRefPattern.MatchString(raw) {
		return "", false
	}
	return raw, true
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func canonicalJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return normalizeJSON(raw)
}

func normalizeJSON(raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return []byte("{}"), nil
	}
	var decoded any
	if err := json.Unmarshal(trimmed, &decoded); err != nil {
		return nil, err
	}
	return json.Marshal(decoded)
}

func jsonBytesEqual(a []byte, b []byte) bool {
	normalizedA, errA := normalizeJSON(a)
	normalizedB, errB := normalizeJSON(b)
	if errA != nil || errB != nil {
		return bytes.Equal(a, b)
	}
	return bytes.Equal(normalizedA, normalizedB)
}

func nullableText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func textOrEmpty(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func descriptionMatches(stored pgtype.Text, desired *string) bool {
	desiredValue := ""
	if desired != nil {
		desiredValue = *desired
	}
	return textOrEmpty(stored) == desiredValue
}

func reconcileProject(ctx context.Context, queries *store.Queries, project desiredProject, dryRun bool, counts *applyCounts) ([]string, error) {
	lines := []string{}
	record := func(line string, action string) {
		lines = append(lines, line)
		counts.add(action)
	}
	existingProject, err := queries.GetProjectBySlug(ctx, project.Slug)
	projectID := pgtype.UUID{}
	if errors.Is(err, pgx.ErrNoRows) {
		if dryRun {
			record(fmt.Sprintf("project %s: created", project.Slug), "created")
			for _, provider := range project.Providers {
				record(fmt.Sprintf("provider %s/%s: created", provider.Type, provider.Name), "created")
			}
			for _, template := range project.Templates {
				record(fmt.Sprintf("template %s: created", template.Name), "created")
			}
			for _, topic := range project.Topics {
				record(fmt.Sprintf("topic %s: created", topic.Slug), "created")
			}
			return lines, nil
		}
		createdProject, err := queries.CreateProject(ctx, store.CreateProjectParams{Name: project.Name, Slug: project.Slug})
		if err != nil {
			return nil, fmt.Errorf("create project: %w", err)
		}
		projectID = createdProject.ID
		record(fmt.Sprintf("project %s: created", project.Slug), "created")
	} else if err != nil {
		return nil, fmt.Errorf("get project by slug: %w", err)
	} else {
		projectID = existingProject.ID
		if existingProject.Name != project.Name {
			if !dryRun {
				if _, err := queries.UpdateProjectName(ctx, store.UpdateProjectNameParams{Name: project.Name, ID: projectID}); err != nil {
					return nil, fmt.Errorf("update project name: %w", err)
				}
			}
			record(fmt.Sprintf("project %s: updated", project.Slug), "updated")
		} else {
			record(fmt.Sprintf("project %s: unchanged", project.Slug), "unchanged")
		}
	}
	for _, provider := range project.Providers {
		action, err := reconcileProvider(ctx, queries, projectID, provider, dryRun)
		if err != nil {
			return nil, err
		}
		record(fmt.Sprintf("provider %s/%s: %s", provider.Type, provider.Name, action), action)
	}
	templates, err := queries.ListTemplatesByProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("list templates: %w", err)
	}
	latestByName := map[string]store.Template{}
	for _, template := range templates {
		if _, seen := latestByName[template.Name]; !seen {
			latestByName[template.Name] = template
		}
	}
	for _, template := range project.Templates {
		action, err := reconcileTemplate(ctx, queries, projectID, template, latestByName, dryRun)
		if err != nil {
			return nil, err
		}
		record(fmt.Sprintf("template %s: %s", template.Name, action), action)
	}
	for _, topic := range project.Topics {
		action, err := reconcileTopic(ctx, queries, projectID, topic, dryRun)
		if err != nil {
			return nil, err
		}
		record(fmt.Sprintf("topic %s: %s", topic.Slug, action), action)
	}
	return lines, nil
}

func reconcileProvider(ctx context.Context, queries *store.Queries, projectID pgtype.UUID, provider desiredProvider, dryRun bool) (string, error) {
	existing, err := queries.GetProviderByNaturalKey(ctx, store.GetProviderByNaturalKeyParams{
		ProjectID:    projectID,
		ProviderType: provider.Type,
		Name:         provider.Name,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if !dryRun {
			if _, err := queries.CreateProvider(ctx, store.CreateProviderParams{
				ProjectID:     projectID,
				ProviderType:  provider.Type,
				Name:          provider.Name,
				Channel:       provider.Channel,
				Priority:      provider.Priority,
				IsActive:      provider.IsActive,
				Config:        provider.ConfigJSON,
				SecretEnvRefs: provider.SecretRefsJSON,
			}); err != nil {
				return "", fmt.Errorf("create provider %s/%s: %w", provider.Type, provider.Name, err)
			}
		}
		return "created", nil
	}
	if err != nil {
		return "", fmt.Errorf("get provider %s/%s: %w", provider.Type, provider.Name, err)
	}
	if jsonBytesEqual(existing.Config, provider.ConfigJSON) && jsonBytesEqual(existing.SecretEnvRefs, provider.SecretRefsJSON) && existing.Priority == provider.Priority && existing.IsActive == provider.IsActive {
		return "unchanged", nil
	}
	if !dryRun {
		if _, err := queries.UpdateProviderByNaturalKey(ctx, store.UpdateProviderByNaturalKeyParams{
			Channel:       provider.Channel,
			Priority:      provider.Priority,
			IsActive:      provider.IsActive,
			Config:        provider.ConfigJSON,
			SecretEnvRefs: provider.SecretRefsJSON,
			ProjectID:     projectID,
			ProviderType:  provider.Type,
			Name:          provider.Name,
		}); err != nil {
			return "", fmt.Errorf("update provider %s/%s: %w", provider.Type, provider.Name, err)
		}
	}
	return "updated", nil
}

func reconcileTemplate(ctx context.Context, queries *store.Queries, projectID pgtype.UUID, template desiredTemplate, latestByName map[string]store.Template, dryRun bool) (string, error) {
	existing, present := latestByName[template.Name]
	if !present {
		if !dryRun {
			if _, err := queries.CreateTemplate(ctx, store.CreateTemplateParams{
				ProjectID:   projectID,
				Name:        template.Name,
				Channel:     template.Channel,
				Description: nullableText(template.Description),
				Content:     template.ContentJSON,
				Variables:   template.VariablesJSON,
			}); err != nil {
				return "", fmt.Errorf("create template %s: %w", template.Name, err)
			}
		}
		return "created", nil
	}
	contentOrChannelOrVariablesDiffer := existing.Channel != template.Channel || !jsonBytesEqual(existing.Content, template.ContentJSON) || !jsonBytesEqual(existing.Variables, template.VariablesJSON)
	if contentOrChannelOrVariablesDiffer {
		if !dryRun {
			if _, err := queries.UpdateTemplateVersioned(ctx, store.UpdateTemplateVersionedParams{
				Channel:     template.Channel,
				Description: nullableText(template.Description),
				Content:     template.ContentJSON,
				Variables:   template.VariablesJSON,
				ID:          existing.ID,
				ProjectID:   projectID,
			}); err != nil {
				return "", fmt.Errorf("update template %s: %w", template.Name, err)
			}
		}
		return "updated", nil
	}
	if !descriptionMatches(existing.Description, template.Description) {
		if !dryRun {
			if _, err := queries.UpdateTemplateDescription(ctx, store.UpdateTemplateDescriptionParams{
				Description: nullableText(template.Description),
				ID:          existing.ID,
				ProjectID:   projectID,
			}); err != nil {
				return "", fmt.Errorf("update template description %s: %w", template.Name, err)
			}
		}
		return "updated", nil
	}
	return "unchanged", nil
}

func reconcileTopic(ctx context.Context, queries *store.Queries, projectID pgtype.UUID, topic desiredTopic, dryRun bool) (string, error) {
	existing, err := queries.GetTopicByNaturalKey(ctx, store.GetTopicByNaturalKeyParams{
		ProjectID: projectID,
		Slug:      topic.Slug,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if !dryRun {
			if _, err := queries.CreateTopic(ctx, store.CreateTopicParams{
				ProjectID:   projectID,
				Slug:        topic.Slug,
				Name:        topic.Name,
				Description: nullableText(topic.Description),
				IsActive:    true,
			}); err != nil {
				return "", fmt.Errorf("create topic %s: %w", topic.Slug, err)
			}
		}
		return "created", nil
	}
	if err != nil {
		return "", fmt.Errorf("get topic %s: %w", topic.Slug, err)
	}
	if existing.Name == topic.Name && descriptionMatches(existing.Description, topic.Description) {
		return "unchanged", nil
	}
	if !dryRun {
		if _, err := queries.UpdateTopicByNaturalKey(ctx, store.UpdateTopicByNaturalKeyParams{
			Name:        topic.Name,
			Description: nullableText(topic.Description),
			IsActive:    existing.IsActive,
			ProjectID:   projectID,
			Slug:        topic.Slug,
		}); err != nil {
			return "", fmt.Errorf("update topic %s: %w", topic.Slug, err)
		}
	}
	return "updated", nil
}
