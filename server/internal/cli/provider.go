package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

func sortedResourceProviderTypes() []string {
	return sortedKeys(requiredSecretsByType)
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
	keys := sortedKeys(refs)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+refs[key])
	}
	return strings.Join(parts, ",")
}

type providerJSONRow struct {
	Type          string            `json:"type"`
	Name          string            `json:"name"`
	Channel       string            `json:"channel"`
	Priority      int32             `json:"priority"`
	IsActive      bool              `json:"is_active"`
	SecretEnvRefs map[string]string `json:"secret_env_refs"`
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
	acceptedSecrets, knownSecrets := requiredSecretsByType[providerType]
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
		if !envRefPattern.MatchString(envVarName) {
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
