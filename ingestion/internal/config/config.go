// Package config reads ingestion settings from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port         string
	LogLevel     string
	DatabaseURL  string
	RedisURL     string
	KafkaBrokers []string
	JobsTopic    string
	SeedFile     string

	SchedulerEnabled bool
	Workers          int
	Tick             time.Duration
	HotInterval      time.Duration
	NormalInterval   time.Duration
	ColdInterval     time.Duration
	CloseAfterMisses int

	RequestsPerSec float64
	UserAgent      string

	RelayEnabled    bool
	RelayInterval   time.Duration
	RelayBatch      int
	OutboxRetention time.Duration // published rows older than this are deleted
}

func Load() (Config, error) {
	var errs []string
	str := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	dur := func(k string, def time.Duration) time.Duration {
		v := os.Getenv(k)
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Sprintf("%s: invalid duration %q", k, v))
			return def
		}
		return d
	}
	num := func(k string, def int) int {
		v := os.Getenv(k)
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Sprintf("%s: invalid positive integer %q", k, v))
			return def
		}
		return n
	}
	boolean := func(k string, def bool) bool {
		v := os.Getenv(k)
		if v == "" {
			return def
		}
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: invalid boolean %q", k, v))
			return def
		}
		return b
	}

	c := Config{
		Port:             str("PORT", "8081"),
		LogLevel:         str("LOG_LEVEL", "info"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RedisURL:         os.Getenv("REDIS_URL"),
		JobsTopic:        str("JOBS_TOPIC", "jobs.changed"),
		SeedFile:         os.Getenv("SEED_FILE"),
		SchedulerEnabled: boolean("SCHEDULER_ENABLED", true),
		Workers:          num("SYNC_WORKERS", 4),
		Tick:             dur("SCHEDULER_TICK", 30*time.Second),
		HotInterval:      dur("SYNC_INTERVAL_HOT", 2*time.Hour),
		NormalInterval:   dur("SYNC_INTERVAL_NORMAL", 24*time.Hour),
		ColdInterval:     dur("SYNC_INTERVAL_COLD", 72*time.Hour),
		CloseAfterMisses: num("CLOSE_AFTER_MISSES", 3),
		UserAgent:        str("HTTP_USER_AGENT", "SkillRadar/0.1 (+https://github.com/caoyuanhao/skillradar)"),
		RelayEnabled:     boolean("RELAY_ENABLED", true),
		RelayInterval:    dur("RELAY_INTERVAL", time.Second),
		RelayBatch:       num("RELAY_BATCH", 200),
		OutboxRetention:  dur("OUTBOX_RETENTION", 7*24*time.Hour),
	}
	rps, err := strconv.ParseFloat(str("HTTP_REQUESTS_PER_SEC", "1"), 64)
	if err != nil || rps <= 0 {
		errs = append(errs, "HTTP_REQUESTS_PER_SEC: must be a positive number")
		rps = 1
	}
	c.RequestsPerSec = rps
	for _, b := range strings.Split(os.Getenv("KAFKA_BROKERS"), ",") {
		if b = strings.TrimSpace(b); b != "" {
			c.KafkaBrokers = append(c.KafkaBrokers, b)
		}
	}

	if c.DatabaseURL == "" {
		errs = append(errs, "DATABASE_URL is required")
	}
	if c.RedisURL == "" {
		errs = append(errs, "REDIS_URL is required (per-company sync locks)")
	}
	if len(c.KafkaBrokers) == 0 && c.RelayEnabled {
		errs = append(errs, "KAFKA_BROKERS is required when the outbox relay is enabled")
	}
	if len(errs) > 0 {
		return c, fmt.Errorf("config: %s", strings.Join(errs, "; "))
	}
	return c, nil
}
