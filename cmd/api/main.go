package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BRostovskiy/EcoMovement/internal/handler"
	"github.com/BRostovskiy/EcoMovement/internal/logger"
	"github.com/BRostovskiy/EcoMovement/internal/repository/postgres"
	"github.com/BRostovskiy/EcoMovement/internal/repository/sqlite"
	"github.com/BRostovskiy/EcoMovement/internal/service"
	"github.com/kouhin/envflag"
)

type config struct {
	LogLevel  string
	LogFormat string
	DBDriver  string
	HTTP      handler.Config
	Postgres  postgres.Config
	SQLite    sqlite.Config
}

func mustLoadConfig() config {
	var c config

	flag.StringVar(&c.LogLevel, "log-level", "info", "log level: debug|info|warn|error")
	flag.StringVar(&c.LogFormat, "log-format", "json", "log format: json|text")
	flag.StringVar(&c.DBDriver, "db-driver", "postgres", "storage backend: postgres|sqlite")

	flag.StringVar(&c.HTTP.Addr, "http-addr", ":8080", "http listen address")
	flag.DurationVar(&c.HTTP.RequestTimeout, "http-request-timeout", 5*time.Second, "request handling timeout")
	flag.DurationVar(&c.HTTP.ReadTimeout, "http-read-timeout", 5*time.Second, "http.Server.ReadTimeout")
	flag.DurationVar(&c.HTTP.WriteTimeout, "http-write-timeout", 10*time.Second, "http.Server.WriteTimeout")
	flag.DurationVar(&c.HTTP.ShutdownTimeout, "http-shutdown-timeout", 10*time.Second, "graceful shutdown budget on SIGTERM")

	flag.StringVar(&c.Postgres.DSN, "db-dsn", "", "postgres DSN (required for db-driver=postgres)")
	flag.IntVar(&c.Postgres.MaxConns, "db-max-conns", 10, "pgxpool max connections")
	flag.IntVar(&c.Postgres.MinConns, "db-min-conns", 1, "pgxpool min connections")
	flag.DurationVar(&c.Postgres.ConnectTimeout, "db-connect-timeout", 5*time.Second, "startup connect/ping budget")

	flag.StringVar(&c.SQLite.Path, "db-path", "evcp.db", "sqlite file path (for db-driver=sqlite)")

	if err := envflag.Parse(); err != nil {
		slog.Error("config parse", "err", err)
		os.Exit(1)
	}
	if c.DBDriver == "postgres" && c.Postgres.DSN == "" {
		slog.Error("--db-dsn (env DB_DSN) is required for db-driver=postgres")
		os.Exit(2)
	}
	return c
}

// openRepo builds the storage adapter selected by cfg.DBDriver. Both satisfy
// service.Repo.
func openRepo(ctx context.Context, cfg config) (service.Repo, func(), error) {
	switch cfg.DBDriver {
	case "postgres":
		pool, err := postgres.OpenPool(ctx, cfg.Postgres)
		if err != nil {
			return nil, nil, err
		}
		return postgres.New(pool), pool.Close, nil
	case "sqlite":
		db, err := sqlite.Open(ctx, cfg.SQLite)
		if err != nil {
			return nil, nil, err
		}
		return sqlite.New(db), func() { _ = db.Close() }, nil
	default:
		return nil, nil, fmt.Errorf("unknown db-driver %q (want postgres|sqlite)", cfg.DBDriver)
	}
}

func main() {
	cfg := mustLoadConfig()

	log := logger.New(cfg.LogLevel, cfg.LogFormat)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	repo, closeRepo, err := openRepo(ctx, cfg)
	if err != nil {
		log.Error("open storage", "driver", cfg.DBDriver, "err", err)
		os.Exit(1)
	}
	defer closeRepo()

	svc := service.New(repo, log.With("component", "service"))
	h := handler.New(svc, log.With("component", "handler"), cfg.HTTP)

	srv := &http.Server{
		Addr:         cfg.HTTP.Addr,
		Handler:      h,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("api listening", "addr", cfg.HTTP.Addr, "driver", cfg.DBDriver)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case <-ctx.Done():
		log.Info("shutdown signal received")
	case err := <-serverErr:
		log.Error("server failed", "err", err)
		os.Exit(1)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown", "err", err)
	}
	log.Info("stopped")
}
