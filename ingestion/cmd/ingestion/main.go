// Command ingestion collects and versions job postings from public ATS boards.
//
//	ingestion            run the service (HTTP API, scheduler, outbox relay)
//	ingestion migrate    apply database migrations and exit
//	ingestion seed FILE  upsert companies from a CSV file and exit
//
// See docs/DESIGN.md §4 ①.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"

	"skillradar/ingestion/internal/api"
	"skillradar/ingestion/internal/config"
	"skillradar/ingestion/internal/connector"
	"skillradar/ingestion/internal/db"
	"skillradar/ingestion/internal/diff"
	"skillradar/ingestion/internal/extractor"
	"skillradar/ingestion/internal/lock"
	"skillradar/ingestion/internal/outbox"
	"skillradar/ingestion/internal/scheduler"
	"skillradar/ingestion/internal/seed"
	"skillradar/ingestion/internal/server"
	"skillradar/ingestion/internal/skills"
	"skillradar/ingestion/internal/store"
	"skillradar/ingestion/internal/syncer"
)

// version is overridden at build time: -ldflags "-X main.version=..."
var version = "dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(os.Getenv("LOG_LEVEL"))}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(ctx, logger)
	case "migrate":
		err = withPool(ctx, func(*store.Store) error { return nil })
	case "seed":
		if len(os.Args) < 3 {
			err = errors.New("usage: ingestion seed FILE")
			break
		}
		err = withPool(ctx, func(s *store.Store) error { return seedCompanies(ctx, s, os.Args[2], logger) })
	case "extract":
		err = extract(ctx, logger)
	case "version":
		fmt.Println(version)
	default:
		err = fmt.Errorf("unknown command %q (want serve | extract | migrate | seed FILE | version)", cmd)
	}
	if err != nil {
		logger.Error("ingestion failed", "cmd", cmd, "err", err)
		os.Exit(1)
	}
}

// withPool opens the database, applies migrations and runs fn.
func withPool(ctx context.Context, fn func(*store.Store) error) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return fn(store.New(pool))
}

func seedCompanies(ctx context.Context, s *store.Store, path string, log *slog.Logger) error {
	seeds, err := seed.LoadFile(path)
	if err != nil {
		return fmt.Errorf("seed %s: %w", path, err)
	}
	n, err := s.UpsertCompanies(ctx, seeds)
	if err != nil {
		return err
	}
	log.Info("companies seeded", "file", path, "rows", len(seeds), "inserted", n)
	return nil
}

func serve(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	st := store.New(pool)
	if cfg.SeedFile != "" {
		if err := seedCompanies(ctx, st, cfg.SeedFile, log); err != nil {
			return err
		}
	}

	ropt, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(ropt)
	defer rdb.Close()

	checkers := []server.Checker{
		server.FuncChecker{Label: "postgres", Fn: pool.Ping},
		server.FuncChecker{Label: "redis", Fn: func(ctx context.Context) error { return rdb.Ping(ctx).Err() }},
	}

	var kafka *kgo.Client
	if cfg.RelayEnabled {
		kafka, err = kgo.NewClient(kgo.SeedBrokers(cfg.KafkaBrokers...), kgo.ProducerLinger(20*time.Millisecond))
		if err != nil {
			return fmt.Errorf("kafka client: %w", err)
		}
		defer kafka.Close()
		if err := retry(ctx, 15, 2*time.Second, func() error {
			return outbox.EnsureTopic(ctx, kafka, cfg.JobsTopic, 3)
		}); err != nil {
			return fmt.Errorf("ensure topic %s: %w", cfg.JobsTopic, err)
		}
		checkers = append(checkers, server.FuncChecker{Label: "kafka", Fn: kafka.Ping})
	}

	httpCfg := connector.DefaultHTTPClientConfig()
	httpCfg.UserAgent, httpCfg.RequestsPerSec = cfg.UserAgent, cfg.RequestsPerSec
	opts := diff.DefaultOptions()
	opts.CloseAfter = cfg.CloseAfterMisses

	sy := &syncer.Syncer{Store: st, Connectors: connector.Default(connector.NewHTTPClient(httpCfg)), Options: opts, Log: log}
	policy := scheduler.DefaultPolicy()
	policy.Intervals = map[string]time.Duration{"hot": cfg.HotInterval, "normal": cfg.NormalInterval, "cold": cfg.ColdInterval}
	sched := &scheduler.Scheduler{Store: st, Syncer: sy, Locker: lock.New(rdb), Policy: policy,
		Workers: cfg.Workers, Tick: cfg.Tick, LockTTL: 15 * time.Minute, Log: log,
		Breaker: scheduler.DefaultBreaker()}

	mux := server.NewMux("ingestion", version, checkers)
	(&api.API{Store: st, Syncer: sy, Trigger: sched, NetworkDown: sched.Breaker.Down, Log: log}).Register(mux)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	var wg sync.WaitGroup
	if cfg.SchedulerEnabled {
		// Jobs of companies deactivated before deactivation closed them.
		if n, err := st.CloseJobsOfInactive(ctx); err != nil {
			log.Error("close jobs of inactive companies", "err", err)
		} else if n > 0 {
			log.Info("closed jobs of inactive companies", "jobs", n)
		}
		wg.Go(func() { sched.Run(ctx) })
	}
	if cfg.RelayEnabled {
		relay := &outbox.Relay{Source: st, Client: kafka, Topic: cfg.JobsTopic, Batch: cfg.RelayBatch,
			Interval: cfg.RelayInterval, Log: log,
			Pruner: st, Retention: cfg.OutboxRetention, PruneEvery: time.Hour}
		wg.Go(func() { relay.Run(ctx) })
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr, "version", version,
			"scheduler", cfg.SchedulerEnabled, "relay", cfg.RelayEnabled)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err = <-errc:
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	wg.Wait() // scheduler finishes in-flight syncs, relay stops polling
	return err
}

// extract runs the skill-extraction service: sync the taxonomy, backfill
// missing/stale versions, then follow jobs.changed (plus an hourly backfill
// as a safety net). Env: DATABASE_URL, KAFKA_BROKERS, TAXONOMY_FILE,
// EXTRACT_WORKERS, PORT (health, default 8083).
func extract(ctx context.Context, log *slog.Logger) error {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	taxPath := os.Getenv("TAXONOMY_FILE")
	if taxPath == "" {
		taxPath = "/data/skills/taxonomy.yaml"
	}
	tax, err := skills.LoadTaxonomy(taxPath)
	if err != nil {
		return err
	}
	workers, _ := strconv.Atoi(os.Getenv("EXTRACT_WORKERS"))

	pool, err := db.Open(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	st := store.New(pool)
	if err := st.SyncTaxonomy(ctx, tax); err != nil {
		return err
	}
	log.Info("taxonomy loaded", "file", taxPath, "version", tax.Version, "skills", len(tax.Skills))

	svc := &extractor.Service{Store: st, Extractor: skills.NewExtractor(tax), Workers: workers,
		BatchSize: 1000, BoilerplateTTL: 6 * time.Hour, Log: log}

	checkers := []server.Checker{server.FuncChecker{Label: "postgres", Fn: pool.Ping}}
	var kafka *kgo.Client
	if brokers := os.Getenv("KAFKA_BROKERS"); brokers != "" {
		kafka, err = kgo.NewClient(
			kgo.SeedBrokers(strings.Split(brokers, ",")...),
			kgo.ConsumerGroup("skill-extractor"),
			kgo.ConsumeTopics(envOr("JOBS_TOPIC", "jobs.changed")),
			kgo.DisableAutoCommit(),
			// A new group starts at the end: history is covered by the backfill.
			kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()),
		)
		if err != nil {
			return err
		}
		defer kafka.Close()
		checkers = append(checkers, server.FuncChecker{Label: "kafka", Fn: kafka.Ping})
	}

	mux := server.NewMux("skill-extractor", version, checkers)
	mux.HandleFunc("GET /v1/extract/status", func(w http.ResponseWriter, r *http.Request) {
		n, err := st.CountStale(r.Context(), tax.Version)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
		fmt.Fprintf(w, `{"taxonomy_version":%q,"skills":%d,"stale_versions":%d}`+"\n", tax.Version, len(tax.Skills), n)
	})
	// Free-text extraction for other services (résumés in core-api).
	// Internal only: the port is not published outside the compose network
	// in server deployments.
	mux.HandleFunc("POST /v1/extract", extractor.TextHandler(svc.Extractor))
	srv := &http.Server{Addr: ":" + envOr("PORT", "8083"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("health server failed", "err", err)
		}
	}()
	defer func() {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	if _, err := svc.Backfill(ctx); err != nil && ctx.Err() == nil {
		return fmt.Errorf("backfill: %w", err)
	}
	var wg sync.WaitGroup
	wg.Go(func() { svc.RunPeriodicBackfill(ctx, time.Hour) })
	if kafka != nil {
		wg.Go(func() { svc.Consume(ctx, kafka) })
	}
	<-ctx.Done()
	wg.Wait()
	return nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func retry(ctx context.Context, attempts int, wait time.Duration, fn func() error) error {
	var err error
	for i := range attempts {
		if err = fn(); err == nil {
			return nil
		}
		if i < attempts-1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
	}
	return err
}

func logLevel(s string) slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(s)); err != nil {
		return slog.LevelInfo
	}
	return l
}
