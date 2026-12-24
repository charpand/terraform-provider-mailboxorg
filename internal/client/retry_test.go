package client_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charpand/terraform-provider-mailboxorg/internal/client"
	"github.com/charpand/terraform-provider-mailboxorg/internal/testutils"
)

func newRetryClient(t *testing.T, url string) *client.Client {
	t.Helper()
	c, err := client.New(client.Config{
		BaseURL: url, APIKey: secretAPIKey,
		MaxRetries: 3, RetryBaseWait: time.Millisecond, MaxRetryWait: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// failingServer answers the first failures requests with fail and then succeeds.
func failingServer(t *testing.T, failures int32, fail http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) <= failures {
			fail(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"result":true}`))
	}))
	t.Cleanup(ts.Close)
	return ts, &requests
}

func status(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}
}

func dropConnection(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

var temporaryFailures = map[string]http.HandlerFunc{
	"429":                status(http.StatusTooManyRequests, ""),
	"502":                status(http.StatusBadGateway, "<html></html>"),
	"503":                status(http.StatusServiceUnavailable, ""),
	"504":                status(http.StatusGatewayTimeout, ""),
	"429 with RPC error": status(http.StatusTooManyRequests, `{"error":{"code":1,"message":"x"}}`),
	"error 494":          status(http.StatusOK, `{"error":{"code":494,"message":"unavailable"}}`),
	"dropped connection": dropConnection,
}

func TestReadRetriesTemporaryFailures(t *testing.T) {
	for name, fail := range temporaryFailures {
		t.Run(name, func(t *testing.T) {
			ts, requests := failingServer(t, 3, fail)
			if err := newRetryClient(t, ts.URL).Read(context.Background(), "mail.get", nil, nil); err != nil {
				t.Fatal(err)
			}
			if requests.Load() != 4 {
				t.Fatalf("want 4 requests, got %d", requests.Load())
			}
		})
		t.Run(name+" until the limit", func(t *testing.T) {
			ts, requests := failingServer(t, 100, fail)
			if err := newRetryClient(t, ts.URL).Read(context.Background(), "mail.get", nil, nil); err == nil {
				t.Fatal("expected error")
			}
			if requests.Load() != 4 {
				t.Fatalf("want 4 requests, got %d", requests.Load())
			}
		})
	}
}

func TestMutateIsSentOnceWhateverTheFailure(t *testing.T) {
	for name, fail := range temporaryFailures {
		t.Run(name, func(t *testing.T) {
			ts, requests := failingServer(t, 100, fail)
			if err := newRetryClient(t, ts.URL).Mutate(context.Background(), "mail.set", nil, nil); err == nil {
				t.Fatal("expected error")
			}
			if requests.Load() != 1 {
				t.Fatalf("mutation sent %d times", requests.Load())
			}
		})
	}
}

func TestPermanentFailuresAreSentOnce(t *testing.T) {
	fails := map[string]http.HandlerFunc{
		"500": status(http.StatusInternalServerError, ""),
		"403": status(http.StatusForbidden, ""),
	}
	for _, code := range []string{"2", "8", "218", "398", "488", "493"} {
		fails["error "+code] = status(http.StatusOK, `{"error":{"code":`+code+`,"message":"no"}}`)
	}
	for name, fail := range fails {
		t.Run(name, func(t *testing.T) {
			ts, requests := failingServer(t, 100, fail)
			if err := newRetryClient(t, ts.URL).Read(context.Background(), "mail.get", nil, nil); err == nil {
				t.Fatal("expected error")
			}
			if requests.Load() != 1 {
				t.Fatalf("sent %d times", requests.Load())
			}
		})
	}
}

func TestLoginIsRetriedBeforeAMutation(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", func(testutils.Call) (any, *testutils.RPCError) {
		if logins.Add(1) == 1 {
			return nil, &testutils.RPCError{Code: 494, Message: "unavailable"}
		}
		return map[string]string{"session": "s"}, nil
	})
	srv.Handle("mail.set", func(testutils.Call) (any, *testutils.RPCError) { return true, nil })
	c, err := client.New(client.Config{
		BaseURL: srv.URL, Username: "user", Password: secretPassword, MaxRetries: 1, RetryBaseWait: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Mutate(context.Background(), "mail.set", nil, nil); err != nil {
		t.Fatal(err)
	}
	if logins.Load() != 2 || len(srv.Calls()) != 3 {
		t.Fatalf("want 2 logins and 1 mutation, got %d logins and %d calls", logins.Load(), len(srv.Calls()))
	}
}

func TestCancellingStopsTheWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ts, requests := failingServer(t, 100, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
		time.AfterFunc(20*time.Millisecond, cancel)
	})
	c, err := client.New(client.Config{BaseURL: ts.URL, APIKey: secretAPIKey, MaxRetries: 3, MaxRetryWait: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = c.Read(ctx, "mail.get", nil, nil)
	if !errors.Is(err, context.Canceled) || time.Since(start) > 5*time.Second || requests.Load() != 1 {
		t.Fatalf("err=%v after %s and %d requests", err, time.Since(start), requests.Load())
	}
}
