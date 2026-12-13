// Command judge runs the code-execution (judge) service.
//
// It runs untrusted programs in disposable Docker containers (internal/sandbox)
// and serves synchronous runs on POST /v1/run for other services. See
// docs/DESIGN.md §4 ⑥f.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/judge/internal/api"
	"skillradar/judge/internal/docker"
	"skillradar/judge/internal/sandbox"
	"skillradar/judge/internal/server"
	"skillradar/judge/internal/worker"
)

// version is overridden at build time: -ldflags "-X main.version=..."
var version = "dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel()}))
	slog.SetDefault(logger)

	checkers, err := server.Checkers(os.Getenv("DATABASE_URL"), os.Getenv("REDIS_URL"), os.Getenv("KAFKA_BROKERS"))
	if err != nil {
		logger.Error("invalid dependency configuration", "err", err)
		os.Exit(1)
	}

	cli, err := docker.New(os.Getenv("DOCKER_HOST"))
	if err != nil {
		logger.Error("invalid DOCKER_HOST", "err", err)
		os.Exit(1)
	}
	judge := sandbox.New(cli, sandbox.Config{
		Image:   envOr("JUDGE_SANDBOX_IMAGE", "skillradar/judge-sandbox:1"),
		Workers: envInt("JUDGE_WORKERS", 2),
	}, logger)
	checkers = append(checkers, sandboxChecker{judge})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The daemon or image may not be ready yet; readiness reports it until then.
	go func() {
		for {
			prepCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := judge.Prepare(prepCtx)
			cancel()
			if err == nil || ctx.Err() != nil {
				return
			}
			logger.Warn("sandbox not ready", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
			}
		}
	}()

	// Queue worker: judge.requests -> sandbox -> practice.submissions + judge.results.
	// Without DATABASE_URL and KAFKA_BROKERS only the synchronous API runs.
	workerDone := make(chan struct{})
	if dbURL, brokers := os.Getenv("DATABASE_URL"), os.Getenv("KAFKA_BROKERS"); dbURL != "" && brokers != "" {
		go func() {
			defer close(workerDone)
			if err := runWorker(ctx, logger, dbURL, strings.Split(brokers, ","), judge); err != nil {
				logger.Error("worker stopped", "err", err)
				stop()
			}
		}()
	} else {
		close(workerDone)
		logger.Info("queue worker disabled (DATABASE_URL or KAFKA_BROKERS not set)")
	}

	mux := server.NewMux("judge", version, checkers)
	api.Register(mux, judge)
	addr := ":" + envOr("PORT", "8082")
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("listening", "addr", addr, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "err", err)
	}
	<-workerDone
}

func runWorker(ctx context.Context, logger *slog.Logger, dbURL string, brokers []string, judge *sandbox.Judge) error {
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	client, err := worker.NewKafkaClient(brokers)
	if err != nil {
		return err
	}
	defer client.Close()
	for {
		ensureCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := worker.EnsureTopics(ensureCtx, client)
		cancel()
		if err == nil {
			break
		}
		logger.Warn("kafka topics not ready", "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(5 * time.Second):
		}
	}
	w := &worker.Worker{
		Store: &worker.Store{DB: pool}, Judge: judge, Kafka: client, Log: logger,
		Config: worker.Config{Workers: envInt("JUDGE_WORKERS", 2)},
	}
	logger.Info("queue worker started", "topic", worker.TopicRequests)
	return w.Run(ctx)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil && v > 0 {
		return v
	}
	return def
}

// sandboxChecker reports readiness of the Docker daemon and sandbox image.
type sandboxChecker struct{ judge *sandbox.Judge }

func (sandboxChecker) Name() string                      { return "sandbox" }
func (c sandboxChecker) Check(ctx context.Context) error { return c.judge.Ready(ctx) }

func logLevel() slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(envOr("LOG_LEVEL", "info"))); err != nil {
		return slog.LevelInfo
	}
	return l
}
