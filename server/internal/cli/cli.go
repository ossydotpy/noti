package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/spf13/cobra"

	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/config"
	"github.com/ossydotpy/noti/server/internal/httpapi"
	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

func Execute() error {
	return NewRootCmd().Execute()
}

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "noti",
		Short:         "noti notification service",
		SilenceUsage:  true,
		SilenceErrors: false,
	}
	root.AddCommand(newServeCmd())
	root.AddCommand(newMigrateCmd())
	root.AddCommand(newInitCmd())
	root.AddCommand(NewApplyCmd())
	root.AddCommand(NewProjectCmd())
	root.AddCommand(NewKeyCmd())
	root.AddCommand(NewProviderCmd())
	root.AddCommand(NewTemplateCmd())
	root.AddCommand(NewTopicCmd())
	root.AddCommand(NewAdminCmd())
	root.AddCommand(NewStatusCmd())
	root.AddCommand(NewDoctorCmd())
	return root
}

func openPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse NOTI_DATABASE_URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	return pool, nil
}

func newServeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP API",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServe(cmd.Context())
		},
	}
}

func runServe(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := openPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	queries := store.New(pool)
	registry := providers.Bundled()
	workers := jobs.NewWorkers(jobs.WorkerDeps{Pool: pool, Queries: queries, Registry: registry, ArchiveDays: cfg.InAppArchiveDays, Logger: logger})
	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  logger,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		Workers: workers,
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(time.Minute), func() (river.JobArgs, *river.InsertOpts) {
				return jobs.DispatchScheduledJobArgs{}, &river.InsertOpts{}
			}, &river.PeriodicJobOpts{ID: "dispatch_scheduled"}),
			river.NewPeriodicJob(river.PeriodicInterval(time.Minute), func() (river.JobArgs, *river.InsertOpts) {
				return jobs.BroadcastReaperJobArgs{}, &river.InsertOpts{}
			}, &river.PeriodicJobOpts{ID: "reap_broadcasts"}),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
				return jobs.CleanupIdempotencyJobArgs{}, &river.InsertOpts{}
			}, &river.PeriodicJobOpts{ID: "cleanup_idempotency"}),
			river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
				return jobs.ArchiveExpiredInAppJobArgs{}, &river.InsertOpts{}
			}, &river.PeriodicJobOpts{ID: "archive_expired_in_app"}),
		},
	})
	if err != nil {
		return fmt.Errorf("create river client: %w", err)
	}
	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewRouter(httpapi.RouterDeps{
			Pool:        pool,
			Queries:     queries,
			RiverClient: riverClient,
			Registry:    registry,
			SATSecret:   cfg.SATSecret,
			IsDev:       cfg.IsDev(),
			Logger:      logger,
			RateLimits: httpapi.RateLimits{
				MintPerMin:    cfg.RateMintPerMin,
				RefreshPerMin: cfg.RateRefreshPerMin,
				FeedPerMin:    cfg.RateFeedPerMin,
				SendPerMin:    cfg.RateSendPerMin,
			},
		}),
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	riverCtx, riverCancel := context.WithCancel(context.Background())
	defer riverCancel()
	if err := riverClient.Start(riverCtx); err != nil {
		return fmt.Errorf("start river client: %w", err)
	}
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()
	logger.Info("server listening", "addr", cfg.HTTPAddr)
	select {
	case err := <-serverErr:
		stopRiverClient(riverClient)
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			stopRiverClient(riverClient)
			return fmt.Errorf("shutdown server: %w", err)
		}
		stopRiverClient(riverClient)
		return nil
	}
}

func stopRiverClient(client *river.Client[pgx.Tx]) {
	stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = client.Stop(stopCtx)
}

func newMigrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Apply database migrations",
		RunE: func(cmd *cobra.Command, args []string) error {
			databaseURL, err := config.DatabaseURL()
			if err != nil {
				return err
			}
			if err := migrate.Up(databaseURL); err != nil {
				return err
			}
			fmt.Println("migrations applied")
			return nil
		},
	}
}

func newInitCmd() *cobra.Command {
	var projectSlug string
	var projectName string
	var apiKeyName string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Migrate and create the first project and API key",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit(cmd.Context(), projectSlug, projectName, apiKeyName)
		},
	}
	cmd.Flags().StringVar(&projectSlug, "project-slug", "my-app", "")
	cmd.Flags().StringVar(&projectName, "project-name", "", "")
	cmd.Flags().StringVar(&apiKeyName, "api-key-name", "default", "")
	return cmd
}

func runInit(ctx context.Context, projectSlug string, projectName string, apiKeyName string) error {
	if projectName == "" {
		projectName = projectSlug
	}
	databaseURL, err := config.DatabaseURL()
	if err != nil {
		return err
	}
	if err := migrate.Up(databaseURL); err != nil {
		return err
	}
	pool, err := openPool(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := store.New(tx)
	if _, err := queries.GetProjectBySlug(ctx, projectSlug); err == nil {
		return fmt.Errorf("project with slug %q already exists", projectSlug)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("check project slug: %w", err)
	}
	rawKey, keyHash, keyPrefix, err := apikey.Generate()
	if err != nil {
		return fmt.Errorf("generate API key: %w", err)
	}
	project, err := queries.CreateProject(ctx, store.CreateProjectParams{Name: projectName, Slug: projectSlug})
	if err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	if _, err := queries.CreateAPIKey(ctx, store.CreateAPIKeyParams{
		ProjectID: project.ID,
		KeyHash:   keyHash,
		KeyPrefix: keyPrefix,
		Name:      apiKeyName,
		ExpiresAt: pgtype.Timestamptz{},
		RevokedAt: pgtype.Timestamptz{},
	}); err != nil {
		return fmt.Errorf("create API key: %w", err)
	}
	starterPath := "noti.yaml"
	if _, err := os.Stat(starterPath); err == nil {
		fmt.Fprintln(os.Stderr, "noti.yaml already exists; leaving it unchanged")
	} else if errors.Is(err, os.ErrNotExist) {
		starter, err := starterYAML(projectSlug, projectName)
		if err != nil {
			return fmt.Errorf("build starter %s: %w", starterPath, err)
		}
		if err := os.WriteFile(starterPath, starter, 0o644); err != nil {
			return fmt.Errorf("write starter %s: %w", starterPath, err)
		}
		fmt.Fprintln(os.Stderr, "wrote starter noti.yaml")
	} else {
		return fmt.Errorf("check starter %s: %w", starterPath, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit init: %w", err)
	}
	fmt.Println(rawKey)
	return nil
}
