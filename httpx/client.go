// Package httpx is a small HTTP client helper providing timeouts, bounded
// retries with backoff, and a hook for injecting authentication. Response
// parsing (XML/JSON) is left to the caller.
package httpx

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// Client wraps an *http.Client with retry behaviour.
type Client struct {
	http       *http.Client
	maxRetries int
	backoff    time.Duration
	log        *slog.Logger
	// AuthFunc, if set, mutates each request before it is sent (e.g. adding
	// query params or headers). It runs on every attempt.
	AuthFunc func(*http.Request)
}

// Option configures a Client.
type Option func(*Client)

// WithTimeout sets the per-request timeout (default 30s).
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.http.Timeout = d }
}

// WithRetries sets the maximum number of retries on 5xx/network errors.
func WithRetries(n int) Option {
	return func(c *Client) { c.maxRetries = n }
}

// WithLogger attaches a logger for request/retry diagnostics.
func WithLogger(l *slog.Logger) Option {
	return func(c *Client) { c.log = l }
}

// WithAuth sets the auth injection hook.
func WithAuth(fn func(*http.Request)) Option {
	return func(c *Client) { c.AuthFunc = fn }
}

// New builds a Client with sane defaults.
func New(opts ...Option) *Client {
	c := &Client{
		http:       &http.Client{Timeout: 30 * time.Second},
		maxRetries: 2,
		backoff:    500 * time.Millisecond,
		log:        slog.Default(),
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Response is the raw outcome of a request.
type Response struct {
	Status int
	Body   []byte
}

// Do executes req, retrying transient failures. The returned Response carries
// the final status and body even for non-2xx responses; callers decide how to
// interpret status codes.
func (c *Client) Do(req *http.Request) (*Response, error) {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			wait := c.backoff * time.Duration(1<<(attempt-1))
			c.log.Debug("retrying request", "attempt", attempt, "wait", wait, "url", req.URL.Redacted())
			select {
			case <-time.After(wait):
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
		}
		// Clone so AuthFunc and the transport see a fresh request each attempt.
		r := req.Clone(req.Context())
		if c.AuthFunc != nil {
			c.AuthFunc(r)
		}
		resp, err := c.http.Do(r)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("server error: %s", resp.Status)
			continue
		}
		c.log.Debug("request complete", "status", resp.StatusCode, "url", r.URL.Redacted())
		return &Response{Status: resp.StatusCode, Body: body}, nil
	}
	return nil, fmt.Errorf("request failed after %d attempts: %w", c.maxRetries+1, lastErr)
}

// Get is a convenience for a context-bound GET request.
func (c *Client) Get(ctx context.Context, url string) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req)
}
