package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/FINTLabs/flais-console/internal/auth/authz"
	"github.com/FINTLabs/flais-console/internal/database"
	"github.com/FINTLabs/flais-console/internal/httpserver"
	"github.com/FINTLabs/flais-console/internal/usersync/usersyncer"
	"github.com/jackc/pgx/v5/pgxpool"
)

type config struct {
	addr   string
	level  slog.Level
	db     *pgxpool.Config
	worker *usersyncer.Worker
	oauth  *oAuthConfig
}

func loadConfig() (config, error) {
	cfg := config{addr: "127.0.0.1:8080", level: slog.LevelInfo}
	if addr := os.Getenv("HTTP_ADDR"); addr != "" {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			return cfg, fmt.Errorf("HTTP_ADDR must be host:port: %w", err)
		}
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return cfg, fmt.Errorf("HTTP_ADDR requires a numeric port from 0 to 65535")
		}
		cfg.addr = addr
	}
	switch strings.ToLower(os.Getenv("LOG_LEVEL")) {
	case "", "info":
	case "debug":
		cfg.level = slog.LevelDebug
	case "warn":
		cfg.level = slog.LevelWarn
	case "error":
		cfg.level = slog.LevelError
	default:
		return cfg, errors.New("invalid LOG_LEVEL: expected debug, info, warn or error")
	}
	if raw, ok := os.LookupEnv("DATABASE_URL"); ok {
		db, err := database.ParseConfig(raw)
		if err != nil {
			return cfg, err
		}
		cfg.db = db
	}
	worker, err := loadSync(cfg.db != nil)
	if err != nil {
		return cfg, err
	}
	cfg.worker = worker
	cfg.oauth, err = loadOAuth(cfg.db != nil)
	return cfg, err
}

func main() {
	cfg, err := loadConfig()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.level}))
	slog.SetDefault(logger)
	if err == nil {
		err = run(cfg)
	}
	if err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run(cfg config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var app http.Handler
	var ready func(context.Context) error
	if cfg.db == nil {
		slog.Info("persistence disabled")
	} else {
		pool, err := pgxpool.NewWithConfig(ctx, cfg.db)
		if err != nil {
			return errors.New("could not initialize database pool")
		}
		defer pool.Close()
		ready = pool.Ping
		if cfg.oauth != nil {
			authorizer, err := authz.New()
			if err != nil {
				return err
			}
			authHandler, err := setupAuthHandler(ctx, *cfg.oauth, slog.Default().With("subsystem", "auth"))
			if err != nil {
				return err
			}
			app = newConsoleRouter(authHandler, authorizer, contextDependencies(pool))
		}
		if cfg.worker != nil {
			stopWorker := startSync(ctx, *cfg.worker, pool)
			defer stopWorker()
		}
	}

	listener, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return fmt.Errorf("listen on HTTP_ADDR %q: %w", cfg.addr, err)
	}
	server := &http.Server{
		Handler:           httpserver.NewHandler(ready, app),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       time.Minute,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelError),
	}

	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()
	slog.Info("server started", "addr", listener.Addr().String())

	select {
	case err = <-done:
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		err = <-done
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	slog.Info("server stopped")
	return nil
}
