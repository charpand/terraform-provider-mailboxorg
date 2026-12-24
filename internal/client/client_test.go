package client_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/charpand/terraform-provider-mailboxorg/internal/client"
	"github.com/charpand/terraform-provider-mailboxorg/internal/testutils"
)

const secretPassword = "canary-password-123"

func newClient(t *testing.T, url string) *client.Client {
	t.Helper()
	c, err := client.New(client.Config{BaseURL: url, Username: "user", Password: secretPassword})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func authHandler(counter *atomic.Int32) testutils.Handler {
	return func(testutils.Call) (any, *testutils.RPCError) {
		n := counter.Add(1)
		return map[string]string{"session": "session-" + string(rune('0'+n)), "level": "admin"}, nil
	}
}

func TestReadLogsInLazilyAndSendsSession(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("hello.innerworld", func(testutils.Call) (any, *testutils.RPCError) { return "hi", nil })

	c := newClient(t, srv.URL)
	if len(srv.Calls()) != 0 {
		t.Fatal("New must not call the API")
	}
	var out string
	for range 2 {
		if err := c.Read(context.Background(), "hello.innerworld", nil, &out); err != nil {
			t.Fatal(err)
		}
	}
	calls := srv.Calls()
	if logins.Load() != 1 || len(calls) != 3 {
		t.Fatalf("want 1 login and 3 calls, got %d logins and %d calls", logins.Load(), len(calls))
	}
	if calls[1].Session != "session-1" || calls[2].Session != "session-1" {
		t.Fatalf("session header not sent: %+v", calls)
	}
	if string(calls[1].Params) != `""` {
		t.Fatalf("nil params should be sent as empty string, got %s", calls[1].Params)
	}
	var authParams map[string]string
	if err := json.Unmarshal(calls[0].Params, &authParams); err != nil || authParams["user"] != "user" || authParams["pass"] != secretPassword {
		t.Fatalf("unexpected auth params %s", calls[0].Params)
	}
}

func TestReadReauthenticatesOnceOnInvalidSession(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("domain.get", func(call testutils.Call) (any, *testutils.RPCError) {
		if call.Session == "session-1" {
			return nil, &testutils.RPCError{Code: 253, Message: "This Auth-ID is invalid"}
		}
		return map[string]string{"domain": "example.com"}, nil
	})

	var out map[string]string
	if err := newClient(t, srv.URL).Read(context.Background(), "domain.get", map[string]string{"domain": "example.com"}, &out); err != nil {
		t.Fatal(err)
	}
	if out["domain"] != "example.com" || logins.Load() != 2 {
		t.Fatalf("out=%v logins=%d", out, logins.Load())
	}
}

func TestReadGivesUpAfterSecondInvalidSession(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("domain.get", func(testutils.Call) (any, *testutils.RPCError) {
		return nil, &testutils.RPCError{Code: 253, Message: "This Auth-ID is invalid"}
	})

	err := newClient(t, srv.URL).Read(context.Background(), "domain.get", nil, nil)
	if !errors.Is(err, client.ErrAuthentication) {
		t.Fatalf("want ErrAuthentication, got %v", err)
	}
	if logins.Load() != 2 {
		t.Fatalf("want exactly 2 logins, got %d", logins.Load())
	}
}

func TestMutateIsNeverReplayedOnInvalidSession(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("mail.del", func(testutils.Call) (any, *testutils.RPCError) {
		return nil, &testutils.RPCError{Code: 253, Message: "This Auth-ID is invalid"}
	})

	err := newClient(t, srv.URL).Mutate(context.Background(), "mail.del", nil, nil)
	if !errors.Is(err, client.ErrAuthentication) {
		t.Fatalf("want ErrAuthentication, got %v", err)
	}
	var n int
	for _, call := range srv.Calls() {
		if call.Method == "mail.del" {
			n++
		}
	}
	if n != 1 || logins.Load() != 1 {
		t.Fatalf("mail.del sent %d times, %d logins", n, logins.Load())
	}
}

func TestConcurrentReadersShareOneRefresh(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("hello.innerworld", func(call testutils.Call) (any, *testutils.RPCError) {
		if call.Session == "session-1" {
			return nil, &testutils.RPCError{Code: 253, Message: "This Auth-ID is invalid"}
		}
		return "hi", nil
	})

	c := newClient(t, srv.URL)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			var out string
			if err := c.Read(context.Background(), "hello.innerworld", nil, &out); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if logins.Load() != 2 {
		t.Fatalf("want 2 logins (initial + one coalesced refresh), got %d", logins.Load())
	}
}

func TestBadCredentialsAreReportedWithoutSecrets(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	srv.Handle("auth", func(testutils.Call) (any, *testutils.RPCError) {
		return nil, &testutils.RPCError{Code: 2, Message: "Access denied"}
	})

	err := newClient(t, srv.URL).Read(context.Background(), "hello.innerworld", nil, nil)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 2 || apiErr.Method != "auth" {
		t.Fatalf("want APIError code 2 from auth, got %v", err)
	}
	if !errors.Is(err, client.ErrAuthentication) {
		t.Fatal("want ErrAuthentication")
	}
	if strings.Contains(err.Error(), secretPassword) {
		t.Fatalf("error leaks the password: %v", err)
	}
}

func TestInvalidBodyIsDecodeError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	t.Cleanup(ts.Close)

	err := newClient(t, ts.URL).Read(context.Background(), "hello.world", nil, nil)
	if !errors.Is(err, client.ErrDecode) {
		t.Fatalf("want ErrDecode, got %v", err)
	}
}

func TestMutateTransportFailureIsAmbiguous(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	c := newClient(t, srv.URL)
	if err := c.Read(context.Background(), "hello.innerworld", nil, nil); err == nil {
		t.Fatal("expected method-not-found from fake server")
	}
	srv.Close()

	err := c.Mutate(context.Background(), "mail.set", nil, nil)
	if !errors.Is(err, client.ErrAmbiguous) || !errors.Is(err, client.ErrTransport) {
		t.Fatalf("want ErrAmbiguous and ErrTransport, got %v", err)
	}
	err = c.Read(context.Background(), "mail.get", nil, nil)
	if !errors.Is(err, client.ErrTransport) || errors.Is(err, client.ErrAmbiguous) {
		t.Fatalf("want plain ErrTransport for reads, got %v", err)
	}
}

func TestCancelledContextIsPassedThrough(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := newClient(t, srv.URL).Read(ctx, "hello.world", nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestNewRequiresCredentials(t *testing.T) {
	if _, err := client.New(client.Config{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestNoPermissionCodeMatchesErrForbidden(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("domain.get", func(testutils.Call) (any, *testutils.RPCError) {
		return nil, &testutils.RPCError{Code: 8, Message: "Sie haben keine Berechtigung, diese Domain zu administrieren"}
	})

	err := newClient(t, srv.URL).Read(context.Background(), "domain.get", nil, nil)
	if !errors.Is(err, client.ErrForbidden) || errors.Is(err, client.ErrAuthentication) {
		t.Fatalf("want ErrForbidden only, got %v", err)
	}
	if logins.Load() != 1 {
		t.Fatalf("code 8 must not trigger a re-login, got %d logins", logins.Load())
	}
}

func TestAPIErrorIncludesStringDetail(t *testing.T) {
	err := &client.APIError{Method: "mail.get", Code: 6, Message: "db problem", Data: "could not resolve mail_dn for x@example.com"}
	want := "mailbox.org mail.get: error 6: db problem (could not resolve mail_dn for x@example.com)"
	if err.Error() != want {
		t.Fatalf("got %q", err.Error())
	}
	if (&client.APIError{Method: "m", Code: 7, Message: "x", Data: map[string]any{"a": 1}}).Error() != "mailbox.org m: error 7: x" {
		t.Fatal("non-string data must not be printed")
	}
}

func TestUnusableResponses(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"non-JSON body", http.StatusOK, "<html>not json</html>", client.ErrDecode},
		{"gateway error", http.StatusBadGateway, "<html>bad gateway</html>", client.ErrTransport},
		{"error status without RPC error", http.StatusInternalServerError, `{}`, client.ErrTransport},
		{"neither result nor error", http.StatusOK, `{}`, client.ErrDecode},
		{"unexpected result type", http.StatusOK, `{"result":42}`, client.ErrDecode},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sent atomic.Int32
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("HPLS-AUTH") == "" {
					_, _ = w.Write([]byte(`{"result":{"session":"s"}}`))
					return
				}
				sent.Add(1)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(ts.Close)
			c := newClient(t, ts.URL)

			var out []string
			err := c.Mutate(context.Background(), "mail.blacklist.add", nil, &out)
			if !errors.Is(err, client.ErrAmbiguous) || !errors.Is(err, tt.want) {
				t.Fatalf("mutate: want ErrAmbiguous and %v, got %v", tt.want, err)
			}
			if sent.Load() != 1 {
				t.Fatalf("mutation sent %d times", sent.Load())
			}
			err = c.Read(context.Background(), "mail.blacklist.list", nil, &out)
			if errors.Is(err, client.ErrAmbiguous) || !errors.Is(err, tt.want) {
				t.Fatalf("read: want plain %v, got %v", tt.want, err)
			}
		})
	}
}

func TestMutateRPCErrorIsNotAmbiguous(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("mail.set", func(testutils.Call) (any, *testutils.RPCError) {
		return nil, &testutils.RPCError{Code: 8, Message: "no permission"}
	})

	err := newClient(t, srv.URL).Mutate(context.Background(), "mail.set", nil, nil)
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || errors.Is(err, client.ErrAmbiguous) {
		t.Fatalf("want a plain APIError, got %v", err)
	}
}

func TestMutateDropsInvalidSession(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	srv.Handle("mail.set", func(call testutils.Call) (any, *testutils.RPCError) {
		if call.Session == "session-1" {
			return nil, &testutils.RPCError{Code: 253, Message: "This Auth-ID is invalid"}
		}
		return true, nil
	})

	c := newClient(t, srv.URL)
	if err := c.Mutate(context.Background(), "mail.set", nil, nil); !errors.Is(err, client.ErrAuthentication) {
		t.Fatalf("want ErrAuthentication, got %v", err)
	}
	for range 2 {
		if err := c.Mutate(context.Background(), "mail.set", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if logins.Load() != 2 || len(srv.Calls()) != 5 {
		t.Fatalf("want 2 logins and 3 mutations, got %d logins and %d calls", logins.Load(), len(srv.Calls()))
	}
}

func TestLateInvalidSessionKeepsNewerSession(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	var logins atomic.Int32
	srv.Handle("auth", authHandler(&logins))
	arrived, release := make(chan struct{}), make(chan struct{})
	invalid := &testutils.RPCError{Code: 253, Message: "This Auth-ID is invalid"}
	srv.Handle("mail.set", func(testutils.Call) (any, *testutils.RPCError) {
		close(arrived)
		<-release
		return nil, invalid
	})
	srv.Handle("mail.get", func(call testutils.Call) (any, *testutils.RPCError) {
		if call.Session == "session-1" {
			return nil, invalid
		}
		return true, nil
	})

	c := newClient(t, srv.URL)
	done := make(chan error)
	go func() { done <- c.Mutate(context.Background(), "mail.set", nil, nil) }()
	<-arrived
	// The read replaces session-1 while the mutation is still in flight.
	if err := c.Read(context.Background(), "mail.get", nil, nil); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, client.ErrAuthentication) {
		t.Fatalf("want ErrAuthentication, got %v", err)
	}
	if err := c.Read(context.Background(), "mail.get", nil, nil); err != nil {
		t.Fatal(err)
	}
	if logins.Load() != 2 {
		t.Fatalf("newer session was dropped: %d logins", logins.Load())
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	var followed atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed.Add(1) }))
	t.Cleanup(target.Close)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(ts.Close)

	err := newClient(t, ts.URL).Mutate(context.Background(), "mail.set", nil, nil)
	if !errors.Is(err, client.ErrTransport) {
		t.Fatalf("want ErrTransport, got %v", err)
	}
	if followed.Load() != 0 {
		t.Fatal("the redirect was followed, so the credentials were sent again")
	}
}

const secretAPIKey = "fake-api-key"

func newKeyClient(t *testing.T, url string) *client.Client {
	t.Helper()
	c, err := client.New(client.Config{BaseURL: url, APIKey: secretAPIKey})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAPIKeyIsSentWithoutLogin(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	srv.Handle("domain.get", func(testutils.Call) (any, *testutils.RPCError) { return true, nil })
	srv.Handle("mail.set", func(testutils.Call) (any, *testutils.RPCError) { return true, nil })

	c := newKeyClient(t, srv.URL)
	if err := c.Read(context.Background(), "domain.get", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Mutate(context.Background(), "mail.set", nil, nil); err != nil {
		t.Fatal(err)
	}
	calls := srv.Calls()
	if len(calls) != 2 {
		t.Fatalf("want 2 calls and no auth, got %+v", calls)
	}
	for _, call := range calls {
		if call.APIKey != secretAPIKey || call.Session != "" {
			t.Fatalf("%s: want the API key and no session header", call.Method)
		}
	}
}

func TestAPIKeyErrors(t *testing.T) {
	tests := []struct {
		code int
		want error
		hint string
	}{
		{488, client.ErrAuthentication, "API key"},
		{493, client.ErrAuthentication, "create a new one"},
		{494, client.ErrTemporary, ""},
		// Cannot happen with a key, but must not start a password login.
		{253, client.ErrAuthentication, ""},
	}
	for _, tt := range tests {
		srv := testutils.NewFakeServer(t)
		srv.Handle("mail.get", func(testutils.Call) (any, *testutils.RPCError) {
			return nil, &testutils.RPCError{Code: tt.code, Message: "message from the API"}
		})

		err := newKeyClient(t, srv.URL).Read(context.Background(), "mail.get", nil, nil)
		if !errors.Is(err, tt.want) {
			t.Fatalf("code %d: want %v, got %v", tt.code, tt.want, err)
		}
		if !strings.Contains(err.Error(), tt.hint) || strings.Contains(err.Error(), secretAPIKey) {
			t.Fatalf("code %d: unexpected message %q", tt.code, err)
		}
		if len(srv.Calls()) != 1 {
			t.Fatalf("code %d: want one request, got %d", tt.code, len(srv.Calls()))
		}
	}
}

func TestAPIKeyMutationWithUnknownOutcomeIsSentOnce(t *testing.T) {
	var sent atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sent.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(ts.Close)

	err := newKeyClient(t, ts.URL).Mutate(context.Background(), "mail.set", nil, nil)
	if !errors.Is(err, client.ErrAmbiguous) || sent.Load() != 1 {
		t.Fatalf("want one request and ErrAmbiguous, got %d and %v", sent.Load(), err)
	}
	if strings.Contains(err.Error(), secretAPIKey) {
		t.Fatal("error leaks the API key")
	}
}

func TestNewRejectsBothAuthMethods(t *testing.T) {
	for _, cfg := range []client.Config{
		{APIKey: secretAPIKey, Username: "user"},
		{APIKey: secretAPIKey, Password: secretPassword},
	} {
		if _, err := client.New(cfg); err == nil {
			t.Fatal("expected error")
		}
	}
}

func TestDomainOwnershipErrorNamesTheTXTRecord(t *testing.T) {
	err := &client.APIError{Method: "domain.add", Code: 218, Message: "wrong data", Data: map[string]any{
		"host": "abc.example.com", "txt": "def", "pass": secretPassword,
	}}
	want := "mailbox.org domain.add: error 218: wrong data. Create a DNS TXT record for abc.example.com with the value def"
	if err.Error() != want {
		t.Fatalf("got %q", err.Error())
	}
	err.Data = map[string]any{"host": "abc.example.com"}
	if err.Error() != "mailbox.org domain.add: error 218: wrong data" {
		t.Fatalf("got %q", err.Error())
	}
}
