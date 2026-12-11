package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/controlplane"
	"github.com/ossydotpy/noti/server/internal/store"
)

type adminKeyJSONRow struct {
	Name       string  `json:"name"`
	KeyPrefix  string  `json:"key_prefix"`
	Scope      string  `json:"scope"`
	CreatedAt  *string `json:"created_at"`
	ExpiresAt  *string `json:"expires_at"`
	RevokedAt  *string `json:"revoked_at"`
	LastUsedAt *string `json:"last_used_at"`
}

func NewAdminCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "admin",
		Short: "Manage control-plane admin keys",
		Long:  "Create, list, and revoke admin keys for the control plane. A raw admin key is printed only once, when it is created.",
	}
	cmd.AddCommand(newAdminCreateCmd())
	cmd.AddCommand(newAdminListCmd())
	cmd.AddCommand(newAdminRevokeCmd())
	return cmd
}

func newAdminCreateCmd() *cobra.Command {
	var name string
	var scope string
	var expiresInDays int
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an admin key",
		Long:  "Create an admin key and print the raw key as the only line on stdout. Store it securely; only its hash and prefix are kept.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdminCreate(cmd, name, scope, expiresInDays)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Name for the admin key, per person or device")
	cmd.Flags().StringVar(&scope, "scope", controlplane.AdminScopeFull, "Admin scope: read, send, or full")
	cmd.Flags().IntVar(&expiresInDays, "expires-in-days", 0, "Expire the key after this many days; when omitted the key does not expire")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newAdminListCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List admin keys",
		Long:  "List admin keys. Raw keys and key hashes are never shown.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdminList(cmd, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print admin keys as a JSON array")
	return cmd
}

func newAdminRevokeCmd() *cobra.Command {
	var prefix string
	cmd := &cobra.Command{
		Use:   "revoke",
		Short: "Revoke an admin key by prefix",
		Long:  "Revoke the single admin key that matches the given key prefix. Refuses when the prefix matches no key or more than one key.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAdminRevoke(cmd, prefix)
		},
	}
	cmd.Flags().StringVar(&prefix, "prefix", "", "Key prefix shown by admin list")
	_ = cmd.MarkFlagRequired("prefix")
	return cmd
}

func runAdminCreate(cmd *cobra.Command, name string, scope string, expiresInDays int) error {
	if name == "" {
		return fmt.Errorf("--name is required")
	}
	if scope != controlplane.AdminScopeRead && scope != controlplane.AdminScopeSend && scope != controlplane.AdminScopeFull {
		return fmt.Errorf("invalid --scope %q: must be read, send, or full", scope)
	}
	if cmd.Flags().Changed("expires-in-days") && expiresInDays <= 0 {
		return fmt.Errorf("--expires-in-days must be greater than 0, got %d", expiresInDays)
	}
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	rawKey, keyHash, keyPrefix, err := apikey.GenerateForPrefix(apikey.AdminPrefix)
	if err != nil {
		return fmt.Errorf("generate admin key: %w", err)
	}
	var expiresAt pgtype.Timestamptz
	if cmd.Flags().Changed("expires-in-days") {
		expiresAt = pgtype.Timestamptz{Time: time.Now().UTC().AddDate(0, 0, expiresInDays), Valid: true}
	}
	if _, err := queries.CreateAdminKey(cmd.Context(), store.CreateAdminKeyParams{
		KeyHash:   keyHash,
		KeyPrefix: keyPrefix,
		Name:      name,
		Scope:     scope,
		ExpiresAt: expiresAt,
		RevokedAt: pgtype.Timestamptz{},
	}); err != nil {
		return fmt.Errorf("create admin key %q: %w", name, err)
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), rawKey)
	return err
}

func runAdminList(cmd *cobra.Command, asJSON bool) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	keys, err := queries.ListAdminKeys(cmd.Context())
	if err != nil {
		return fmt.Errorf("list admin keys: %w", err)
	}
	if asJSON {
		rows := []adminKeyJSONRow{}
		for _, key := range keys {
			rows = append(rows, adminKeyJSONRow{
				Name:       key.Name,
				KeyPrefix:  key.KeyPrefix,
				Scope:      key.Scope,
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
			key.Scope,
			formatResourceTimestamp(key.CreatedAt),
			formatResourceTimestamp(key.ExpiresAt),
			formatResourceTimestamp(key.RevokedAt),
			formatResourceTimestamp(key.LastUsedAt),
		})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"NAME", "PREFIX", "SCOPE", "CREATED", "EXPIRES", "REVOKED", "LAST_USED"}, rows)
}

func runAdminRevoke(cmd *cobra.Command, prefix string) error {
	queries, closePool, err := openResourceStore(cmd.Context())
	if err != nil {
		return err
	}
	defer closePool()
	matches, err := queries.ListAdminKeysByPrefix(cmd.Context(), prefix)
	if err != nil {
		return fmt.Errorf("find admin key with prefix %q: %w", prefix, err)
	}
	if len(matches) == 0 {
		return fmt.Errorf("no admin key with prefix %q", prefix)
	}
	if len(matches) > 1 {
		return fmt.Errorf("prefix %q matches %d keys; refusing to revoke ambiguously", prefix, len(matches))
	}
	revokedRows, err := queries.RevokeAdminKeyByID(cmd.Context(), matches[0].ID)
	if err != nil {
		return fmt.Errorf("revoke admin key with prefix %q: %w", prefix, err)
	}
	if revokedRows == 0 {
		return errors.New("admin key " + prefix + " is already revoked")
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "revoked %s\n", prefix)
	return err
}
