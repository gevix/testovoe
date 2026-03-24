// Package main is the entrypoint for the subscription service API.
//
// @title           Subscription Service API
// @version         1.0
// @description     REST API for aggregating user online subscription data.
// @termsOfService  http://swagger.io/terms/
//
// @contact.name    API Support
// @contact.email   support@example.com
//
// @license.name  MIT
//
// @host      localhost:8080
// @BasePath  /api/v1
package main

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

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"

	_ "subscription-service/docs"
	"subscription-service/internal/config"
	"subscription-service/internal/handler"
	"subscription-service/internal/repository/postgres"
	"subscription-service/internal/service"
	"subscription-service/pkg/logger"
)

func main() {
	// Load .env if present (ignore error in Docker where env vars are injected directly)
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", slog.Any("error", err))
		os.Exit(1)
	}

	log := logger.New(cfg.Log.Level)
	slog.SetDefault(log)

	log.Info("starting subscription service", slog.String("port", cfg.HTTP.Port))

	// Connect to DB
	db, err := sqlx.Connect("postgres", cfg.Postgres.DSN())
	if err != nil {
		log.Error("failed to connect to postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Run migrations
	if err := runMigrations(cfg.Postgres.DSN(), cfg.Migrations.Path, log); err != nil {
		log.Error("migrations failed", slog.Any("error", err))
		os.Exit(1)
	}

	// Wire up layers
	repo := postgres.NewSubscriptionRepository(db)
	svc := service.NewSubscriptionService(repo, log)
	subHandler := handler.NewSubscriptionHandler(svc, log)
	router := handler.NewRouter(subHandler, log)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.HTTP.Port),
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Info("http server listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server error", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	<-quit
	log.Info("shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Error("server forced to shutdown", slog.Any("error", err))
	}
	log.Info("server stopped")
}

func runMigrations(dsn, path string, log *slog.Logger) error {
	sourceURL := fmt.Sprintf("file://%s", path)
	m, err := migrate.New(sourceURL, dsn)
	if err != nil {
		return fmt.Errorf("create migrate instance: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil {
		if errors.Is(err, migrate.ErrNoChange) {
			log.Info("migrations: no changes")
			return nil
		}
		return fmt.Errorf("run migrations: %w", err)
	}
	log.Info("migrations applied successfully")
	return nil
}
