package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

const (
	// DefaultMaxRetries is the number of retries the provider allows a read.
	DefaultMaxRetries = 3
	// DefaultMaxRetryWait caps the wait before one retry.
	DefaultMaxRetryWait = 30 * time.Second
	// defaultRetryBaseWait is the wait the backoff doubles from.
	defaultRetryBaseWait = 500 * time.Millisecond
)

// retryableError marks a failure after which a repeatable request may be sent
// again. It reads as the error it wraps.
type retryableError struct {
	error
	// after is the wait the server asked for with Retry-After, or zero.
	after time.Duration
}

func (e *retryableError) Unwrap() error { return e.error }

// retryableStatus reports the HTTP statuses of a temporary failure. mailbox.org
// documents no rate limit, so no API error code stands for one.
func retryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// send performs a repeatable request, retrying temporary failures with
// exponential backoff. It must never be used for a mutation.
func (c *Client) send(ctx context.Context, method string, params any, session string) (json.RawMessage, error) {
	for attempt := 1; ; attempt++ {
		raw, err := c.roundTrip(ctx, method, params, session, false, attempt)
		var retryable *retryableError
		if err == nil || attempt > c.maxRetries || !errors.As(err, &retryable) {
			return raw, err
		}
		timer := time.NewTimer(c.retryDelay(attempt, retryable.after))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("mailbox.org %s: %w", method, ctx.Err())
		case <-timer.C:
		}
	}
}

// retryDelay is the wait after the given attempt: what the server asked for,
// or else a doubling delay with jitter, both capped at the maximum wait.
func (c *Client) retryDelay(attempt int, after time.Duration) time.Duration {
	if after > 0 {
		return min(after, c.maxRetryWait)
	}
	delay := c.retryBaseWait
	for i := 1; i < attempt && delay < c.maxRetryWait; i++ {
		delay *= 2
	}
	delay = min(delay, c.maxRetryWait)
	// Between half and all of the delay, so that callers do not retry in step.
	return delay/2 + rand.N(delay/2+1) //nolint:gosec // jitter, not a secret
}

// parseRetryAfter reads a Retry-After header, in seconds or as an HTTP date.
// It returns zero when there is no usable wait.
func parseRetryAfter(header string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseInt(header, 10, 64); err == nil {
		// Bounded so that the multiplication cannot overflow.
		return time.Duration(max(0, min(seconds, 1<<31))) * time.Second
	}
	if date, err := http.ParseTime(header); err == nil {
		return max(0, date.Sub(now))
	}
	return 0
}
