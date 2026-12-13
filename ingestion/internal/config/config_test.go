package config

import (
	"strings"
	"testing"
	"time"
)

// required sets the variables Load cannot do without.
func required(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("REDIS_URL", "redis://x")
	t.Setenv("KAFKA_BROKERS", "a:9092")
}

func TestDefaults(t *testing.T) {
	required(t)
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8081" || c.Workers != 4 || c.Tick != 30*time.Second || c.CloseAfterMisses != 3 ||
		c.HotInterval != 2*time.Hour || c.NormalInterval != 24*time.Hour || c.ColdInterval != 72*time.Hour ||
		c.RequestsPerSec != 1 || !c.SchedulerEnabled || !c.RelayEnabled || c.OutboxRetention != 7*24*time.Hour ||
		c.JobsTopic != "jobs.changed" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestOverridesAndBrokerList(t *testing.T) {
	required(t)
	t.Setenv("KAFKA_BROKERS", " a:9092, ,b:9092 ")
	t.Setenv("SYNC_WORKERS", "16")
	t.Setenv("SYNC_INTERVAL_HOT", "45m")
	t.Setenv("HTTP_REQUESTS_PER_SEC", "0.5")
	t.Setenv("SCHEDULER_ENABLED", "false")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.KafkaBrokers) != 2 || c.KafkaBrokers[0] != "a:9092" || c.KafkaBrokers[1] != "b:9092" {
		t.Fatalf("brokers %q", c.KafkaBrokers)
	}
	if c.Workers != 16 || c.HotInterval != 45*time.Minute || c.RequestsPerSec != 0.5 || c.SchedulerEnabled {
		t.Fatalf("overrides not applied: %+v", c)
	}
}

// Every bad value is reported at once, so one restart fixes them all.
func TestAllErrorsReportedTogether(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("REDIS_URL", "")
	t.Setenv("KAFKA_BROKERS", "")
	t.Setenv("SYNC_WORKERS", "0")
	t.Setenv("SCHEDULER_TICK", "-5s")
	t.Setenv("SYNC_INTERVAL_COLD", "3 days")
	t.Setenv("RELAY_ENABLED", "maybe")
	t.Setenv("HTTP_REQUESTS_PER_SEC", "-1")
	_, err := Load()
	if err == nil {
		t.Fatal("bad config accepted")
	}
	for _, want := range []string{"DATABASE_URL", "REDIS_URL", "SYNC_WORKERS", "SCHEDULER_TICK", "SYNC_INTERVAL_COLD",
		"RELAY_ENABLED", "HTTP_REQUESTS_PER_SEC", "KAFKA_BROKERS"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %s: %v", want, err)
		}
	}
}

func TestKafkaOptionalWithoutRelay(t *testing.T) {
	required(t)
	t.Setenv("KAFKA_BROKERS", "")
	t.Setenv("RELAY_ENABLED", "false")
	if _, err := Load(); err != nil {
		t.Fatalf("brokers required without the relay: %v", err)
	}
}
