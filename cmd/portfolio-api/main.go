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

	"github.com/deylon999/cryptofolio/internal/auth"
	"github.com/deylon999/cryptofolio/internal/config"
	"github.com/deylon999/cryptofolio/internal/httpapi"
	"github.com/deylon999/cryptofolio/internal/portfolio"
	"github.com/deylon999/cryptofolio/internal/prices"
	"github.com/deylon999/cryptofolio/internal/storage/postgres"
	"github.com/deylon999/cryptofolio/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	boot, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	pool, err := postgres.Open(boot, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := postgres.Migrate(boot, pool, migrations.FS); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	tokens := auth.NewIssuer(cfg.JWTSecret, cfg.JWTTTL)
	users := auth.NewService(postgres.NewUserRepo(pool), tokens)
	folio := portfolio.NewService(
		postgres.NewTransactionRepo(pool),
		prices.NewClient(cfg.CoinGeckoBaseURL, cfg.CoinGeckoAPIKey, cfg.PriceCacheTTL),
	)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.NewRouter(log, users, folio, tokens, pool.Ping),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}

	serving := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr, "price_cache_ttl", cfg.PriceCacheTTL.String())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serving <- err
		}
		close(serving)
	}()

	select {
	case err := <-serving:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(shutdown)
}
