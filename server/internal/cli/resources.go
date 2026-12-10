package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/config"
	"github.com/ossydotpy/noti/server/internal/store"
)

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
