package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/ossydotpy/noti/server/internal/controlplane"
)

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

func runTemplatePush(cmd *cobra.Command, projectSlug string, filePath string) error {
	rawFile, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read template file %q: %w", filePath, err)
	}
	var parsed templatePushFile
	if err := yaml.Unmarshal(rawFile, &parsed); err != nil {
		return fmt.Errorf("parse template file %q: %w", filePath, err)
	}
	fields := controlplane.ValidateTemplate(parsed.Name, parsed.Channel, parsed.Content)
	if !fields.Empty() {
		return fmt.Errorf("template file %q: %s", filePath, strings.Join(fields.Messages(), "; "))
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
	templateRow, action, err := controlplane.UpsertTemplate(cmd.Context(), queries, project.ID, parsed.Name, parsed.Channel, parsed.Description, parsed.Content, parsed.Variables)
	if err != nil {
		return fmt.Errorf("push template %q in project %q: %w", parsed.Name, projectSlug, err)
	}
	switch action {
	case controlplane.TemplateCreated:
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "created template %s v%d\n", parsed.Name, templateRow.Version)
	case controlplane.TemplateUpdated:
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "updated template %s v%d\n", parsed.Name, templateRow.Version)
	case controlplane.TemplateDescriptionOnly:
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "updated template %s v%d (description only)\n", parsed.Name, templateRow.Version)
	default:
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "template %s v%d unchanged\n", parsed.Name, templateRow.Version)
	}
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
	latest := controlplane.LatestTemplates(templateRows)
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
