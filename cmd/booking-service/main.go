package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	bookinghttp "github.com/example/coworking/internal/booking/adapters/http"
	"github.com/example/coworking/internal/booking/application"
	"github.com/example/coworking/internal/booking/infrastructure/bus/dummy"
	"github.com/example/coworking/internal/booking/infrastructure/outbox"
	"github.com/example/coworking/internal/booking/infrastructure/policy"
	policydummy "github.com/example/coworking/internal/booking/infrastructure/policy/dummy"
	"github.com/example/coworking/internal/booking/infrastructure/postgres"
	"github.com/example/coworking/internal/booking/infrastructure/transaction"
	"github.com/example/coworking/internal/config"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		return 1
	}

	// Set up structured logging.
	var logLevel slog.Level
	switch cfg.LogLevel {
	case "debug":
		logLevel = slog.LevelDebug
	case "warn":
		logLevel = slog.LevelWarn
	case "error":
		logLevel = slog.LevelError
	default:
		logLevel = slog.LevelInfo
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))
	slog.SetDefault(logger)

	connectCtx, cancelConnect := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := postgres.NewPool(connectCtx, cfg.PostgresDSN())
	cancelConnect()
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		return 1
	}
	defer pool.Close()

	repo := postgres.NewBookingRepository(pool)
	uow := transaction.NewUnitOfWork(pool)
	bus := dummy.NewEventBus()
	poller := outbox.NewOutboxPoller(pool, bus, 5*time.Second)
	checker := policy.NewAvailabilityChecker(repo)
	priceCalculator := policydummy.NewPriceCalculator()
	svc := application.NewService(repo, checker, priceCalculator, uow, logger)
	handler := bookinghttp.NewRouter(svc, logger)

	// Create HTTP server.
	srv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      handler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Graceful shutdown on SIGINT / SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var wg sync.WaitGroup
	wg.Go(func() {
		poller.Run(ctx)
	})

	var serverErr error
	wg.Go(func() {
		logger.Info("starting booking service", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			serverErr = err
			stop()
		}
	})

	<-ctx.Done()
	logger.Info("shutting down gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	shutdownErr := srv.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		logger.Error("shutdown error", "error", shutdownErr)
		if err := srv.Close(); err != nil {
			logger.Error("server close error", "error", err)
		}
	}

	wg.Wait()

	logger.Info("server stopped")
	if serverErr != nil || shutdownErr != nil {
		return 1
	}
	return 0
}
