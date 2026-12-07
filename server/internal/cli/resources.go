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
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/config"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

var resourceProjectSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

var resourceTopicSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

var resourceEnvVarPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var resourceProviderSecretKeys = map[string][]string{
	"expo":    {"access_token"},
	"fcm":     {"private_key"},
	"apns":    {"auth_key"},
	"arkesel": {"api_key"},
	"hubtel":  {"client_id", "client_secret"},
}

func openResourceStore(ctx context.Context) (*store.Queries, func(), error) {
	databaseURL, err := config.DatabaseURL()
	if err != nil {
		return nil, nil, err
	}
	pool, err := openPool(ctx, databaseURL)
	if err != nil {
		return nil, nil, err
	}
	return store.New(pool), pool.Close, nil
}

func requireProjectBySlug(ctx context.Context, queries *store.Queries, slug string) (store.Project, error) {
	project, err := queries.GetProjectBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Project{}, fmt.Errorf("project %q not found", slug)
	}
	if err != nil {
		return store.Project{}, fmt.Errorf("get project %q: %w", slug, err)
	}
	return project, nil
}

func formatResourceTimestamp(value pgtype.Timestamptz) string {
	if !value.Valid {
		return "-"
	}
	return value.Time.UTC().Format(time.RFC3339)
}

func formatResourceJSONTimestamp(value pgtype.Timestamptz) *string {
	if !value.Valid {
		return nil
	}
	formatted := value.Time.UTC().Format(time.RFC3339)
	return &formatted
}

func resourceTextPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func resourceTextValue(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func writeResourceTable(out io.Writer, header []string, rows [][]string) error {
	writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, strings.Join(header, "\t")); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(writer, strings.Join(row, "\t")); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func writeResourceJSON(out io.Writer, value any) error {
	return json.NewEncoder(out).Encode(value)
}

func slugifyTopicName(name string) (string, error) {
	lowered := strings.ToLower(name)
	var builder strings.Builder
	for _, char := range lowered {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') {
			builder.WriteRune(char)
			continue
		}
		if builder.Len() > 0 {
			current := builder.String()
			if !strings.HasSuffix(current, "-") {
				builder.WriteRune('-')
			}
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		return "", fmt.Errorf("cannot derive slug from name %q", name)
	}
	return slug, nil
}

func sortedResourceProviderTypes() []string {
	types := make([]string, 0, len(resourceProviderSecretKeys))
	for providerType := range resourceProviderSecretKeys {
		types = append(types, providerType)
	}
	sort.Strings(types)
	return types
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

func parseResourceSecretRefs(raw []byte) (map[string]string, error) {
	refs := map[string]string{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return refs, nil
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		return nil, err
	}
	if refs == nil {
		refs = map[string]string{}
	}
	return refs, nil
}

func formatResourceSecretRefs(refs map[string]string) string {
	if len(refs) == 0 {
		return "-"
	}
	keys := make([]string, 0, len(refs))
	for key := range refs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+refs[key])
	}
	return strings.Join(parts, ",")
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

type projectJSONRow struct {
	ID        string  `json:"id"`
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	CreatedAt *string `json:"created_at"`
	UpdatedAt *string `json:"updated_at"`
}

type apiKeyJSONRow struct {
	Name       string  `json:"name"`
	KeyPrefix  string  `json:"key_prefix"`
	CreatedAt  *string `json:"created_at"`
	ExpiresAt  *string `json:"expires_at"`
	RevokedAt  *string `json:"revoked_at"`
	LastUsedAt *string `json:"last_used_at"`
}

type providerJSONRow struct {
	Type          string            `json:"type"`
	Name          string            `json:"name"`
	Channel       string            `json:"channel"`
	Priority      int32             `json:"priority"`
	IsActive      bool              `json:"is_active"`
	SecretEnvRefs map[string]string `json:"secret_env_refs"`
}

type templateJSONRow struct {
	Name     string `json:"name"`
	Channel  string `json:"channel"`
	Version  int32  `json:"version"`
	IsActive bool   `json:"is_active"`
}

type topicJSONRow struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Slug            string  `json:"slug"`
	Description     *string `json:"description"`
	IsActive        bool    `json:"is_active"`
	SubscriberCount int32   `json:"subscriber_count"`
	CreatedAt       *string `json:"created_at"`
	UpdatedAt       *string `json:"updated_at"`
}

func NewProjectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage projects",
		Long:  "Create and list projects. A project scopes API keys, providers, templates, and topics.",
	}
	cmd.AddCommand(newProjectCreateCmd())
	cmd.AddCommand(newProjectListCmd())
	return cmd
}

func newProjectCreateCmd() *cobra.Command {
	var slug string
	var name string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a project",
		Long:  "Create a project with the given slug and display name. The slug must start with a lowercase letter or digit and may contain lowercase letters, digits, and hyphens.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProjectCreate(cmd, slug, name)
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "Project slug")
	cmd.Flags().StringVar(&name, "name", "", "Project display name")
	_ = cmd.MarkFlagRequired("slug")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newProjectListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List projects",
		Long:  "List all projects ordered by slug. Use --json to print a JSON array.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProjectList(cmd, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print projects as a JSON array")
	return cmd
}

func runProjectCreate(cmd *cobra.Command, slug string, name string) error {
	if !resourceProjectSlugPattern.MatchString(slug) {
		return fmt.Errorf("invalid project slug %q", slug)
	}
	if name == "" {
		return fmt.Errorf("--name is required for project slug %q", slug)
	}
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	if _, err := queries.GetProjectBySlug(cmd.Context(), slug); err == nil {
		return fmt.Errorf("project with slug %q already exists", slug)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check project slug %q: %w", slug, err)
	}
	if _, err := queries.CreateProject(cmd.Context(), store.CreateProjectParams{Name: name, Slug: slug}); err != nil {
		return fmt.Errorf("create project with slug %q: %w", slug, err)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "created project %s\n", slug)
	return err
}

func runProjectList(cmd *cobra.Command, asJSON bool) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	projects, err := queries.ListProjects(cmd.Context())
	if err != nil {
		return fmt.Errorf("list projects: %w", err)
	}
	if asJSON {
		rows := []projectJSONRow{}
		for _, project := range projects {
			rows = append(rows, projectJSONRow{
				ID:        project.ID.String(),
				Slug:      project.Slug,
				Name:      project.Name,
				CreatedAt: formatResourceJSONTimestamp(project.CreatedAt),
				UpdatedAt: formatResourceJSONTimestamp(project.UpdatedAt),
			})
		}
		return writeResourceJSON(cmd.OutOrStdout(), rows)
	}
	rows := [][]string{}
	for _, project := range projects {
		rows = append(rows, []string{project.Slug, project.Name, formatResourceTimestamp(project.CreatedAt)})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"SLUG", "NAME", "CREATED_AT"}, rows)
}

func NewKeyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "key",
		Short: "Manage API keys",
		Long:  "Create, list, and revoke project API keys. A raw key is printed only once, when it is created.",
	}
	cmd.AddCommand(newKeyCreateCmd())
	cmd.AddCommand(newKeyListCmd())
	cmd.AddCommand(newKeyRevokeCmd())
	return cmd
}

func newKeyCreateCmd() *cobra.Command {
	var projectSlug string
	var name string
	var expiresInDays int
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an API key",
		Long:  "Create an API key for a project and print the raw key as the only line on stdout. Store it securely; only its hash and prefix are kept.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runKeyCreate(cmd, projectSlug, name, expiresInDays)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Id of the project, given as its slug")
	cmd.Flags().StringVar(&name, "name", "", "Name for the API key")
	cmd.Flags().IntVar(&expiresInDays, "expires-in-days", 0, "Expire the key after this many days; when omitted the key does not expire")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newKeyListCmd() *cobra.Command {
	var projectSlug string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List API keys for a project",
		Long:  "List API keys for a project by slug. Raw keys and key hashes are never shown.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runKeyList(cmd, projectSlug, asJSON)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print API keys as a JSON array")
	_ = cmd.MarkFlagRequired("project")
	return cmd
}

func newKeyRevokeCmd() *cobra.Command {
	var projectSlug string
	var prefix string
	cmd := &cobra.Command{
		Use:   "revoke",
		Short: "Revoke an API key by prefix",
		Long:  "Revoke the single API key in a project that matches the given key prefix. Refuses when the prefix matches no key or more than one key.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runKeyRevoke(cmd, projectSlug, prefix)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().StringVar(&prefix, "prefix", "", "Key prefix shown by key list")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("prefix")
	return cmd
}

func runKeyCreate(cmd *cobra.Command, projectSlug string, name string, expiresInDays int) error {
	if cmd.Flags().Changed("expires-in-days") && expiresInDays <= 0 {
		return fmt.Errorf("--expires-in-days must be greater than 0, got %d", expiresInDays)
	}
	if name == "" {
		return fmt.Errorf("--name is required for project %q", projectSlug)
	}
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	rawKey, keyHash, keyPrefix, err := apikey.Generate()
	if err != nil {
		return fmt.Errorf("generate API key: %w", err)
	}
	var expiresAt pgtype.Timestamptz
	if cmd.Flags().Changed("expires-in-days") {
		expiresAt = pgtype.Timestamptz{Time: time.Now().UTC().AddDate(0, 0, expiresInDays), Valid: true}
	}
	if _, err := queries.CreateAPIKey(cmd.Context(), store.CreateAPIKeyParams{
		ProjectID: project.ID,
		KeyHash:   keyHash,
		KeyPrefix: keyPrefix,
		Name:      name,
		ExpiresAt: expiresAt,
		RevokedAt: pgtype.Timestamptz{},
	}); err != nil {
		return fmt.Errorf("create API key %q in project %q: %w", name, projectSlug, err)
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), rawKey)
	return err
}

func runKeyList(cmd *cobra.Command, projectSlug string, asJSON bool) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	keys, err := queries.ListAPIKeysByProject(cmd.Context(), project.ID)
	if err != nil {
		return fmt.Errorf("list API keys in project %q: %w", projectSlug, err)
	}
	if asJSON {
		rows := []apiKeyJSONRow{}
		for _, key := range keys {
			rows = append(rows, apiKeyJSONRow{
				Name:       key.Name,
				KeyPrefix:  key.KeyPrefix,
				CreatedAt:  formatResourceJSONTimestamp(key.CreatedAt),
				ExpiresAt:  formatResourceJSONTimestamp(key.ExpiresAt),
				RevokedAt:  formatResourceJSONTimestamp(key.RevokedAt),
				LastUsedAt: formatResourceJSONTimestamp(key.LastUsedAt),
			})
		}
		return writeResourceJSON(cmd.OutOrStdout(), rows)
	}
	rows := [][]string{}
	for _, key := range keys {
		rows = append(rows, []string{
			key.Name,
			key.KeyPrefix,
			formatResourceTimestamp(key.CreatedAt),
			formatResourceTimestamp(key.ExpiresAt),
			formatResourceTimestamp(key.RevokedAt),
			formatResourceTimestamp(key.LastUsedAt),
		})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"NAME", "PREFIX", "CREATED", "EXPIRES", "REVOKED", "LAST_USED"}, rows)
}

func runKeyRevoke(cmd *cobra.Command, projectSlug string, prefix string) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	matches, err := queries.ListAPIKeysByPrefix(cmd.Context(), store.ListAPIKeysByPrefixParams{ProjectID: project.ID, KeyPrefix: prefix})
	if err != nil {
		return fmt.Errorf("find API key with prefix %q in project %q: %w", prefix, projectSlug, err)
	}
	if len(matches) == 0 {
		return fmt.Errorf("no API key with prefix %q in project %q", prefix, projectSlug)
	}
	if len(matches) > 1 {
		return fmt.Errorf("prefix %q matches %d keys; refusing to revoke ambiguously", prefix, len(matches))
	}
	revokedRows, err := queries.RevokeAPIKeyByID(cmd.Context(), store.RevokeAPIKeyByIDParams{ID: matches[0].ID, ProjectID: project.ID})
	if err != nil {
		return fmt.Errorf("revoke API key with prefix %q in project %q: %w", prefix, projectSlug, err)
	}
	if revokedRows == 0 {
		return fmt.Errorf("API key %s is already revoked", prefix)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "revoked %s\n", prefix)
	return err
}

func NewProviderCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "provider",
		Short: "Manage notification providers",
		Long:  "Add, list, and test project notification providers. Secret values are referenced by environment variable name and are never stored.",
	}
	cmd.AddCommand(newProviderAddCmd())
	cmd.AddCommand(newProviderListCmd())
	cmd.AddCommand(newProviderTestCmd())
	return cmd
}

func newProviderAddCmd() *cobra.Command {
	var projectSlug string
	var providerType string
	var name string
	var priority int32
	var configJSON string
	var secrets []string
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a provider to a project",
		Long:  "Add a provider of the given type to a project. Pass each secret as --secret LOGICAL=ENVVAR; the environment variable must be set, and only its name is stored.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProviderAdd(cmd, projectSlug, providerType, name, priority, configJSON, secrets)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().StringVar(&providerType, "type", "", "Provider type")
	cmd.Flags().StringVar(&name, "name", "", "Provider name within the project")
	cmd.Flags().Int32Var(&priority, "priority", 0, "Provider priority; lower values are tried first")
	cmd.Flags().StringVar(&configJSON, "config", "{}", "Provider configuration as a JSON object")
	cmd.Flags().StringArrayVar(&secrets, "secret", nil, "Secret reference as LOGICAL=ENVVAR; may be repeated")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("type")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newProviderListCmd() *cobra.Command {
	var projectSlug string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List providers for a project",
		Long:  "List providers for a project by slug, showing secret environment variable names only.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProviderList(cmd, projectSlug, asJSON)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print providers as a JSON array")
	_ = cmd.MarkFlagRequired("project")
	return cmd
}

func newProviderTestCmd() *cobra.Command {
	var projectSlug string
	var providerType string
	var name string
	cmd := &cobra.Command{
		Use:   "test",
		Short: "Test a provider connection",
		Long:  "Test the connection for a configured provider using its stored config and secret environment references.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProviderTest(cmd, projectSlug, providerType, name)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().StringVar(&providerType, "type", "", "Provider type")
	cmd.Flags().StringVar(&name, "name", "", "Provider name within the project")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("type")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func runProviderAdd(cmd *cobra.Command, projectSlug string, providerType string, name string, priority int32, configJSON string, secrets []string) error {
	registry := providers.Bundled()
	implementation, knownType := registry.Get(providerType)
	acceptedSecrets, knownSecrets := resourceProviderSecretKeys[providerType]
	if !knownType || !knownSecrets {
		return fmt.Errorf("unknown provider type %q (valid types: %s)", providerType, strings.Join(sortedResourceProviderTypes(), ", "))
	}
	if name == "" {
		return fmt.Errorf("--name is required for provider type %q in project %q", providerType, projectSlug)
	}
	var configObject map[string]json.RawMessage
	if err := json.Unmarshal([]byte(configJSON), &configObject); err != nil || configObject == nil {
		return fmt.Errorf("invalid --config for provider type %q: must be a JSON object", providerType)
	}
	if err := registry.ValidateConfig(providerType, json.RawMessage(configJSON)); err != nil {
		return err
	}
	accepted := append([]string{}, acceptedSecrets...)
	sort.Strings(accepted)
	secretRefs := map[string]string{}
	for _, secret := range secrets {
		index := strings.Index(secret, "=")
		if index < 0 {
			return fmt.Errorf("invalid --secret %q: expected LOGICAL=ENVVAR", secret)
		}
		logicalName := secret[:index]
		envVarName := secret[index+1:]
		found := false
		for _, acceptedName := range accepted {
			if logicalName == acceptedName {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("--secret key %q is not accepted for provider type %q (accepted: %s)", logicalName, providerType, strings.Join(accepted, ", "))
		}
		if !resourceEnvVarPattern.MatchString(envVarName) {
			return fmt.Errorf("invalid secret env var name %q in --secret %q", envVarName, secret)
		}
		if os.Getenv(envVarName) == "" {
			return fmt.Errorf("secret env var %q for %q is not set or empty", envVarName, logicalName)
		}
		secretRefs[logicalName] = envVarName
	}
	missing := []string{}
	for _, requiredName := range accepted {
		if _, present := secretRefs[requiredName]; !present {
			missing = append(missing, requiredName)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required secret(s) for provider type %q: %s", providerType, strings.Join(missing, ", "))
	}
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	if _, err := queries.GetProviderByNaturalKey(cmd.Context(), store.GetProviderByNaturalKeyParams{ProjectID: project.ID, ProviderType: providerType, Name: name}); err == nil {
		return fmt.Errorf("%s/%s already exists in project %s; use noti apply to update", providerType, name, projectSlug)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check provider %s/%s in project %q: %w", providerType, name, projectSlug, err)
	}
	secretRefsJSON, err := json.Marshal(secretRefs)
	if err != nil {
		return fmt.Errorf("encode secret refs for provider %s/%s: %w", providerType, name, err)
	}
	if _, err := queries.CreateProvider(cmd.Context(), store.CreateProviderParams{
		ProjectID:     project.ID,
		ProviderType:  providerType,
		Name:          name,
		Channel:       implementation.Channel(),
		Priority:      priority,
		IsActive:      true,
		Config:        []byte(configJSON),
		SecretEnvRefs: secretRefsJSON,
	}); err != nil {
		return fmt.Errorf("create provider %s/%s in project %q: %w", providerType, name, projectSlug, err)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "created provider %s/%s\n", providerType, name)
	return err
}

func runProviderList(cmd *cobra.Command, projectSlug string, asJSON bool) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	providerRows, err := queries.ListProvidersByProject(cmd.Context(), project.ID)
	if err != nil {
		return fmt.Errorf("list providers in project %q: %w", projectSlug, err)
	}
	if asJSON {
		rows := []providerJSONRow{}
		for _, providerRow := range providerRows {
			refs, err := parseResourceSecretRefs(providerRow.SecretEnvRefs)
			if err != nil {
				return fmt.Errorf("parse secret_env_refs for provider %s/%s: %w", providerRow.ProviderType, providerRow.Name, err)
			}
			rows = append(rows, providerJSONRow{
				Type:          providerRow.ProviderType,
				Name:          providerRow.Name,
				Channel:       providerRow.Channel,
				Priority:      providerRow.Priority,
				IsActive:      providerRow.IsActive,
				SecretEnvRefs: refs,
			})
		}
		return writeResourceJSON(cmd.OutOrStdout(), rows)
	}
	rows := [][]string{}
	for _, providerRow := range providerRows {
		refs, err := parseResourceSecretRefs(providerRow.SecretEnvRefs)
		if err != nil {
			return fmt.Errorf("parse secret_env_refs for provider %s/%s: %w", providerRow.ProviderType, providerRow.Name, err)
		}
		rows = append(rows, []string{
			providerRow.ProviderType,
			providerRow.Name,
			providerRow.Channel,
			strconv.FormatInt(int64(providerRow.Priority), 10),
			strconv.FormatBool(providerRow.IsActive),
			formatResourceSecretRefs(refs),
		})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"TYPE", "NAME", "CHANNEL", "PRIORITY", "ACTIVE", "SECRETS"}, rows)
}

func runProviderTest(cmd *cobra.Command, projectSlug string, providerType string, name string) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	row, err := queries.GetProviderByNaturalKey(cmd.Context(), store.GetProviderByNaturalKeyParams{ProjectID: project.ID, ProviderType: providerType, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("provider %s/%s not found in project %q", providerType, name, projectSlug)
	}
	if err != nil {
		return fmt.Errorf("get provider %s/%s in project %q: %w", providerType, name, projectSlug, err)
	}
	implementation, _ := providers.Bundled().Get(providerType)
	tester, supportsTesting := implementation.(providers.Tester)
	if !supportsTesting {
		return fmt.Errorf("%s does not support connection testing", providerType)
	}
	secrets, err := providers.ResolveSecrets(json.RawMessage(row.SecretEnvRefs))
	if err != nil {
		return err
	}
	ok, message := tester.TestConnection(cmd.Context(), json.RawMessage(row.Config), secrets)
	if !ok {
		return errors.New(message)
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), message)
	return err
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
				Name:     templateRow.Name,
				Channel:  templateRow.Channel,
				Version:  templateRow.Version,
				IsActive: templateRow.IsActive,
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
			strconv.FormatBool(templateRow.IsActive),
		})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"NAME", "CHANNEL", "VERSION", "ACTIVE"}, rows)
}

func NewTopicCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "topic",
		Short: "Manage topics",
		Long:  "Create and list project topics that subscribers can subscribe to.",
	}
	cmd.AddCommand(newTopicCreateCmd())
	cmd.AddCommand(newTopicListCmd())
	return cmd
}

func newTopicCreateCmd() *cobra.Command {
	var projectSlug string
	var name string
	var slug string
	var description string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a topic",
		Long:  "Create a topic in a project. When --slug is omitted, the slug is derived from the topic name.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTopicCreate(cmd, projectSlug, name, slug, description)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().StringVar(&name, "name", "", "Topic display name")
	cmd.Flags().StringVar(&slug, "slug", "", "Topic slug; derived from the name when omitted")
	cmd.Flags().StringVar(&description, "description", "", "Topic description")
	_ = cmd.MarkFlagRequired("project")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newTopicListCmd() *cobra.Command {
	var projectSlug string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List topics for a project",
		Long:  "List topics for a project by slug.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTopicList(cmd, projectSlug, asJSON)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project", "", "Project slug")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print topics as a JSON array")
	_ = cmd.MarkFlagRequired("project")
	return cmd
}

func runTopicCreate(cmd *cobra.Command, projectSlug string, name string, slug string, description string) error {
	if name == "" {
		return fmt.Errorf("--name is required for project %q", projectSlug)
	}
	topicSlug := slug
	if topicSlug != "" {
		if !resourceTopicSlugPattern.MatchString(topicSlug) {
			return fmt.Errorf("invalid topic slug %q", topicSlug)
		}
	} else {
		derivedSlug, err := slugifyTopicName(name)
		if err != nil {
			return err
		}
		topicSlug = derivedSlug
	}
	descriptionText := pgtype.Text{}
	if description != "" {
		descriptionText = pgtype.Text{String: description, Valid: true}
	}
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	if _, err := queries.GetTopicByNaturalKey(cmd.Context(), store.GetTopicByNaturalKeyParams{ProjectID: project.ID, Slug: topicSlug}); err == nil {
		return fmt.Errorf("topic with slug %q already exists in project %q", topicSlug, projectSlug)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check topic slug %q in project %q: %w", topicSlug, projectSlug, err)
	}
	if _, err := queries.CreateTopic(cmd.Context(), store.CreateTopicParams{
		ProjectID:   project.ID,
		Slug:        topicSlug,
		Name:        name,
		Description: descriptionText,
		IsActive:    true,
	}); err != nil {
		return fmt.Errorf("create topic with slug %q in project %q: %w", topicSlug, projectSlug, err)
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "created topic %s\n", topicSlug)
	return err
}

func runTopicList(cmd *cobra.Command, projectSlug string, asJSON bool) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	project, err := requireProjectBySlug(cmd.Context(), queries, projectSlug)
	if err != nil {
		return err
	}
	topicRows, err := queries.ListTopicsByProject(cmd.Context(), project.ID)
	if err != nil {
		return fmt.Errorf("list topics in project %q: %w", projectSlug, err)
	}
	if asJSON {
		rows := []topicJSONRow{}
		for _, topicRow := range topicRows {
			rows = append(rows, topicJSONRow{
				ID:              topicRow.ID.String(),
				Name:            topicRow.Name,
				Slug:            topicRow.Slug,
				Description:     resourceTextPtr(topicRow.Description),
				IsActive:        topicRow.IsActive,
				SubscriberCount: topicRow.SubscriberCount,
				CreatedAt:       formatResourceJSONTimestamp(topicRow.CreatedAt),
				UpdatedAt:       formatResourceJSONTimestamp(topicRow.UpdatedAt),
			})
		}
		return writeResourceJSON(cmd.OutOrStdout(), rows)
	}
	rows := [][]string{}
	for _, topicRow := range topicRows {
		rows = append(rows, []string{
			topicRow.Name,
			topicRow.Slug,
			strconv.FormatBool(topicRow.IsActive),
			strconv.FormatInt(int64(topicRow.SubscriberCount), 10),
		})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"NAME", "SLUG", "ACTIVE", "SUBSCRIBER_COUNT"}, rows)
}
