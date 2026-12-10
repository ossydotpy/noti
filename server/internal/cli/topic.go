package cli

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/store"
)

func resourceTextPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func slugifyTopicName(name string) (string, error) {
	slug := slugify(name)
	if slug == "" {
		return "", fmt.Errorf("cannot derive slug from name %q", name)
	}
	return slug, nil
}

type topicJSONRow struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Slug            string  `json:"slug"`
	Description     *string `json:"description"`
	SubscriberCount int32   `json:"subscriber_count"`
	CreatedAt       *string `json:"created_at"`
	UpdatedAt       *string `json:"updated_at"`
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
		if !topicSlugPattern.MatchString(topicSlug) {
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
			strconv.FormatInt(int64(topicRow.SubscriberCount), 10),
		})
	}
	return writeResourceTable(cmd.OutOrStdout(), []string{"NAME", "SLUG", "SUBSCRIBER_COUNT"}, rows)
}
