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
}

type applyProvider struct {
	Type     string            `yaml:"type"`
	Name     string            `yaml:"name"`
	Priority *int              `yaml:"priority"`
	IsActive *bool             `yaml:"is_active"`
	Config   map[string]any    `yaml:"config"`
	Secrets  map[string]string `yaml:"secrets"`
}

type desiredProject struct {
	Slug      string
	Name      string
	Providers []desiredProvider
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
		Short: "Reconcile projects and providers from a YAML file",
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
