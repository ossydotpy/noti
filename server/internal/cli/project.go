package cli

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/controlplane"
	"github.com/ossydotpy/noti/server/internal/store"
)

type projectJSONRow struct {
	ID        string  `json:"id"`
	Slug      string  `json:"slug"`
	Name      string  `json:"name"`
	CreatedAt *string `json:"created_at"`
	UpdatedAt *string `json:"updated_at"`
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
	if !controlplane.ProjectSlugPattern.MatchString(slug) {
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
