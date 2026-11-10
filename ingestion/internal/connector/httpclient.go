package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// StatusError is returned for non-2xx responses that were not retried away.
type StatusError struct {
	Code int
	URL  string
}

func (e *StatusError) Error() string { return fmt.Sprintf("GET %s: HTTP %d", e.URL, e.Code) }

// HTTPClientConfig tunes politeness and resilience.
type HTTPClientConfig struct {
	UserAgent      string
	RequestsPerSec float64       // per host
	Timeout        time.Duration // per attempt
	MaxRetries     int           // retries on 429 / 5xx / network errors
	MaxBodyBytes   int64
	BaseBackoff    time.Duration
	MaxBackoff     time.Duration
}

func DefaultHTTPClientConfig() HTTPClientConfig {
	return HTTPClientConfig{
		UserAgent:      "SkillRadar/0.1 (+https://github.com/caoyuanhao/skillradar)",
		RequestsPerSec: 1,
		Timeout:        30 * time.Second,
		MaxRetries:     3,
		MaxBodyBytes:   64 << 20,
		BaseBackoff:    time.Second,
		MaxBackoff:     30 * time.Second,
	}
}

// HTTPClient is a polite JSON fetcher: one token-bucket limiter per host,
// exponential backoff with jitter, Retry-After support and a body size cap.
type HTTPClient struct {
	cfg  HTTPClientConfig
	http *http.Client

	mu       sync.Mutex
	limiters map[string]*rate.Limiter

	sleep func(ctx context.Context, d time.Duration) error // swappable in tests
}

func NewHTTPClient(cfg HTTPClientConfig) *HTTPClient {
	return &HTTPClient{
		cfg:      cfg,
		http:     &http.Client{Timeout: cfg.Timeout},
		limiters: map[string]*rate.Limiter{},
		sleep:    sleepCtx,
	}
}

func (c *HTTPClient) limiter(host string) *rate.Limiter {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.limiters[host]
	if !ok {
		l = rate.NewLimiter(rate.Limit(c.cfg.RequestsPerSec), 1)
		c.limiters[host] = l
	}
	return l
}

// GetJSON GETs rawURL and decodes the JSON body into v.
func (c *HTTPClient) GetJSON(ctx context.Context, rawURL string, v any) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt <= c.cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			if err := c.sleep(ctx, c.backoff(attempt, lastErr)); err != nil {
				return err
			}
		}
		if err := c.limiter(u.Host).Wait(ctx); err != nil {
			return err
		}
		retry, err := c.do(ctx, rawURL, v)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry {
			return err
		}
	}
	return fmt.Errorf("giving up after %d attempts: %w", c.cfg.MaxRetries+1, lastErr)
}

// retryAfterError carries a server-requested delay.
type retryAfterError struct {
	StatusError
	after time.Duration
}

func (c *HTTPClient) do(ctx context.Context, rawURL string, v any) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return true, err // network error: retry
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return false, fmt.Errorf("%w: %w", ErrNotFound, &StatusError{Code: resp.StatusCode, URL: rawURL})
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		se := StatusError{Code: resp.StatusCode, URL: rawURL}
		if d, ok := parseRetryAfter(resp.Header.Get("Retry-After")); ok {
			return true, &retryAfterError{StatusError: se, after: d}
		}
		return true, &se
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return false, &StatusError{Code: resp.StatusCode, URL: rawURL}
	}

	// Stream-decode instead of ReadAll + Unmarshal: large boards (thousands
	// of postings with descriptions) are tens of MB, and holding the raw
	// bytes next to the decoded structs roughly doubles peak memory.
	lr := &io.LimitedReader{R: resp.Body, N: c.cfg.MaxBodyBytes + 1}
	if err := json.NewDecoder(lr).Decode(v); err != nil {
		if lr.N <= 0 {
			return false, fmt.Errorf("GET %s: response larger than %d bytes", rawURL, c.cfg.MaxBodyBytes)
		}
		var netErr interface{ Timeout() bool }
		if errors.As(err, &netErr) || errors.Is(err, io.ErrUnexpectedEOF) {
			return true, fmt.Errorf("GET %s: read body: %w", rawURL, err) // truncated transfer: retry
		}
		return false, fmt.Errorf("GET %s: decode JSON: %w", rawURL, err)
	}
	if lr.N <= 0 {
		return false, fmt.Errorf("GET %s: response larger than %d bytes", rawURL, c.cfg.MaxBodyBytes)
	}
	return false, nil
}

func (c *HTTPClient) backoff(attempt int, lastErr error) time.Duration {
	var ra *retryAfterError
	if errors.As(lastErr, &ra) {
		return min(ra.after, c.cfg.MaxBackoff)
	}
	d := c.cfg.BaseBackoff << (attempt - 1)
	d = min(d, c.cfg.MaxBackoff)
	// full jitter in [d/2, d]
	return d/2 + time.Duration(rand.Int64N(int64(d/2)+1))
}

func parseRetryAfter(h string) (time.Duration, bool) {
	if h == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(h); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second, true
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(time.Until(t), 0), true
	}
	return 0, false
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
