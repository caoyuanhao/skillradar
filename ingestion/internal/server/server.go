// Package server holds the HTTP surface shared by every ingestion process:
// liveness (/healthz), readiness (/readyz) and build info.
package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Checker reports whether one dependency is usable.
type Checker interface {
	Name() string
	Check(ctx context.Context) error
}

// FuncChecker adapts a client's ping function (pgx, go-redis, franz-go).
type FuncChecker struct {
	Label string
	Fn    func(ctx context.Context) error
}

func (c FuncChecker) Name() string                    { return c.Label }
func (c FuncChecker) Check(ctx context.Context) error { return c.Fn(ctx) }

// TCPChecker verifies a dependency is reachable on the network. Used where
// no client exists yet; real client pings (FuncChecker) are preferred.
type TCPChecker struct {
	Label string
	Addr  string
}

func (c TCPChecker) Name() string { return c.Label }

func (c TCPChecker) Check(ctx context.Context) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		return err
	}
	return conn.Close()
}

// HostPortFromURL extracts host:port from a URL such as
// postgres://u:p@postgres:5432/db, falling back to defaultPort.
func HostPortFromURL(raw, defaultPort string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	host, port := u.Hostname(), u.Port()
	if port == "" {
		port = defaultPort
	}
	return net.JoinHostPort(host, port), nil
}

// Checkers builds TCP checkers from the standard environment variables.
// Empty values are skipped so a service only checks what it is configured for.
func Checkers(databaseURL, redisURL, kafkaBrokers string) ([]Checker, error) {
	var out []Checker
	if databaseURL != "" {
		addr, err := HostPortFromURL(databaseURL, "5432")
		if err != nil {
			return nil, err
		}
		out = append(out, TCPChecker{Label: "postgres", Addr: addr})
	}
	if redisURL != "" {
		addr, err := HostPortFromURL(redisURL, "6379")
		if err != nil {
			return nil, err
		}
		out = append(out, TCPChecker{Label: "redis", Addr: addr})
	}
	if kafkaBrokers != "" {
		// Readiness needs one reachable broker, not all of them.
		first := strings.TrimSpace(strings.Split(kafkaBrokers, ",")[0])
		out = append(out, TCPChecker{Label: "kafka", Addr: first})
	}
	return out, nil
}

type checkResult struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type healthResponse struct {
	Service string                 `json:"service"`
	Version string                 `json:"version"`
	Status  string                 `json:"status"`
	Checks  map[string]checkResult `json:"checks,omitempty"`
}

// NewMux returns the base router. Callers add their own routes to it.
func NewMux(service, version string, checkers []Checker) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, healthResponse{Service: service, Version: version, Status: "UP"})
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		results := make(map[string]checkResult, len(checkers))
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, c := range checkers {
			wg.Add(1)
			go func(c Checker) {
				defer wg.Done()
				res := checkResult{Status: "UP"}
				if err := c.Check(ctx); err != nil {
					res = checkResult{Status: "DOWN", Error: err.Error()}
				}
				mu.Lock()
				results[c.Name()] = res
				mu.Unlock()
			}(c)
		}
		wg.Wait()

		status, code := "UP", http.StatusOK
		for _, res := range results {
			if res.Status != "UP" {
				status, code = "DOWN", http.StatusServiceUnavailable
				break
			}
		}
		writeJSON(w, code, healthResponse{Service: service, Version: version, Status: status, Checks: results})
	})

	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
