package cli

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/store"
)

type apiKeyJSONRow struct {
	Name       string  `json:"name"`
	KeyPrefix  string  `json:"key_prefix"`
	CreatedAt  *string `json:"created_at"`
	ExpiresAt  *string `json:"expires_at"`
	RevokedAt  *string `json:"revoked_at"`
	LastUsedAt *string `json:"last_used_at"`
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
