package client

import (
	"testing"
	"time"
)

func TestRetryDelay(t *testing.T) {
	c := &Client{retryBaseWait: time.Second, maxRetryWait: 10 * time.Second}
	for attempt, limit := range map[int]time.Duration{
		1: time.Second, 2: 2 * time.Second, 3: 4 * time.Second, 5: 10 * time.Second, 100: 10 * time.Second,
	} {
		for range 50 {
			if d := c.retryDelay(attempt, 0); d < limit/2 || d > limit {
				t.Fatalf("attempt %d: delay %s outside %s..%s", attempt, d, limit/2, limit)
			}
		}
	}
	if d := c.retryDelay(1, 7*time.Second); d != 7*time.Second {
		t.Fatalf("Retry-After not honoured: %s", d)
	}
	if d := c.retryDelay(1, time.Hour); d != 10*time.Second {
		t.Fatalf("Retry-After not capped: %s", d)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)
	for header, want := range map[string]time.Duration{
		"":                              0,
		"soon":                          0,
		"-5":                            0,
		"12":                            12 * time.Second,
		"99999999999999":                (1 << 31) * time.Second,
		"Fri, 02 Jan 2026 15:00:30 GMT": 30 * time.Second,
		"Fri, 02 Jan 2026 14:00:00 GMT": 0,
	} {
		if got := parseRetryAfter(header, now); got != want {
			t.Errorf("%q: got %s, want %s", header, got, want)
		}
	}
}
