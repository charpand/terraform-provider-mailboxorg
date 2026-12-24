// Package client is a Terraform-independent client for the mailbox.org JSON-RPC API.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// DefaultBaseURL is the mailbox.org API endpoint.
const DefaultBaseURL = "https://api.mailbox.org/v1/"

// DefaultTimeout bounds a single HTTP request.
const DefaultTimeout = 60 * time.Second

// Config configures a Client.
type Config struct {
	BaseURL  string
	Username string
	Password string
	// APIKey is the alternative to Username and Password.
	APIKey  string
	Timeout time.Duration
	// MaxRetries is how often a read is sent again after a temporary failure.
	// Zero disables retries; mutations are never retried.
	MaxRetries int
	// RetryBaseWait is the wait the backoff doubles from; MaxRetryWait caps the
	// wait before one retry. Zero means the default.
	RetryBaseWait time.Duration
	MaxRetryWait  time.Duration
	HTTPClient    *http.Client
	// Observe, if set, is called after every request that was sent.
	Observe func(ctx context.Context, request Request)
}

// Request describes a sent request for logging. It deliberately has no
// parameters, headers or bodies.
type Request struct {
	Method string
	// Attempt counts from 1.
	Attempt int
	// Status is the HTTP status, or zero without a response.
	Status int
	// Code is the API error code, or zero without an error object.
	Code     int
	Duration time.Duration
}

// Client talks to the mailbox.org API. With an API key it sends the key on
// every request. Otherwise it logs in lazily and shares one session between
// concurrent callers. It is safe for concurrent use.
type Client struct {
	baseURL    string
	username   string
	password   string
	apiKey     string
	httpClient *http.Client

	maxRetries    int
	retryBaseWait time.Duration
	maxRetryWait  time.Duration
	observe       func(context.Context, Request)

	mu         sync.Mutex
	session    string
	generation uint64
}

// New builds a Client. No network call is made until the first request.
func New(cfg Config) (*Client, error) {
	switch {
	case cfg.APIKey != "" && (cfg.Username != "" || cfg.Password != ""):
		return nil, errors.New("client: set either an API key or a username and password, not both")
	case cfg.APIKey == "" && (cfg.Username == "" || cfg.Password == ""):
		return nil, errors.New("client: an API key or a username and password are required")
	}
	c := &Client{
		baseURL:    cfg.BaseURL,
		username:   cfg.Username,
		password:   cfg.Password,
		apiKey:     cfg.APIKey,
		httpClient: cfg.HTTPClient,

		maxRetries:    cfg.MaxRetries,
		retryBaseWait: cfg.RetryBaseWait,
		maxRetryWait:  cfg.MaxRetryWait,
		observe:       cfg.Observe,
	}
	if c.retryBaseWait <= 0 {
		c.retryBaseWait = defaultRetryBaseWait
	}
	if c.maxRetryWait <= 0 {
		c.maxRetryWait = DefaultMaxRetryWait
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	if c.httpClient == nil {
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = DefaultTimeout
		}
		c.httpClient = &http.Client{Timeout: timeout}
	}
	// A redirect would carry the credentials to another URL and, for 307 and
	// 308, send a mutation a second time. The copy leaves the caller's client as it is.
	httpClient := *c.httpClient
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.httpClient = &httpClient
	return c, nil
}

// Read performs a repeatable (side-effect free) call, retrying temporary
// failures. If the session turns out
// to be invalid it logs in again once and resends the request.
func (c *Client) Read(ctx context.Context, method string, params, out any) error {
	return c.call(ctx, method, params, out, false)
}

// Mutate performs a call with side effects. It is never resent automatically.
// An error object from the API, including an invalid session, is returned as an
// APIError; any other failure to get a usable answer after sending, including a
// result that does not fit out, yields ErrAmbiguous.
func (c *Client) Mutate(ctx context.Context, method string, params, out any) error {
	return c.call(ctx, method, params, out, true)
}

func (c *Client) call(ctx context.Context, method string, params, out any, mutating bool) error {
	if c.apiKey != "" {
		raw, err := c.perform(ctx, method, params, "", mutating)
		if err != nil {
			return err
		}
		return decode(method, raw, out, mutating)
	}

	session, gen, err := c.ensureSession(ctx)
	if err != nil {
		return err
	}
	raw, err := c.perform(ctx, method, params, session, mutating)
	var apiErr *APIError
	if !mutating && errors.As(err, &apiErr) && apiErr.Code == codeInvalidAuthID {
		session, err = c.refreshSession(ctx, gen)
		if err != nil {
			return err
		}
		raw, err = c.perform(ctx, method, params, session, mutating)
	}
	if err != nil {
		// A mutation is not resent, but the next call must not reuse the session.
		if mutating && errors.As(err, &apiErr) && apiErr.Code == codeInvalidAuthID {
			c.dropSession(gen)
		}
		return err
	}
	return decode(method, raw, out, mutating)
}

// perform sends a mutation exactly once and everything else with retries.
func (c *Client) perform(ctx context.Context, method string, params any, session string, mutating bool) (json.RawMessage, error) {
	if mutating {
		return c.roundTrip(ctx, method, params, session, true, 1)
	}
	return c.send(ctx, method, params, session)
}

// decode decodes a result; for a mutation that failure leaves the outcome unknown.
func decode(method string, raw json.RawMessage, out any, mutating bool) error {
	if err := decodeResult(method, raw, out); err != nil {
		if mutating {
			return fmt.Errorf("%w: %w", ErrAmbiguous, err)
		}
		return err
	}
	return nil
}

func decodeResult(method string, raw json.RawMessage, out any) error {
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("mailbox.org %s: unexpected result shape: %w: %v", method, ErrDecode, err)
	}
	return nil
}
