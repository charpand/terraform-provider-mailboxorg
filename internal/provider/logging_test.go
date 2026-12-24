package provider

import (
	"bytes"
	"context"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charpand/terraform-provider-mailboxorg/internal/client"
	"github.com/charpand/terraform-provider-mailboxorg/internal/testutils"
	"github.com/hashicorp/terraform-plugin-log/tflogtest"
)

func TestDebugLogHasNoSecretsOrParameters(t *testing.T) {
	srv := testutils.NewFakeServer(t)
	srv.Handle("auth", func(testutils.Call) (any, *testutils.RPCError) {
		return map[string]string{"session": "canary-session"}, nil
	})
	var reads atomic.Int32
	srv.Handle("mail.get", func(testutils.Call) (any, *testutils.RPCError) {
		if reads.Add(1) == 1 {
			return nil, &testutils.RPCError{Code: 494, Message: "canary-message", Data: "canary-data"}
		}
		return "canary-result", nil
	})

	c, err := client.New(client.Config{
		BaseURL: srv.URL, Username: "canary-user", Password: "canary-password",
		MaxRetries: 1, RetryBaseWait: time.Millisecond, Observe: logRequest,
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	ctx := tflogtest.RootLogger(context.Background(), &out)
	if err := c.Read(ctx, "mail.get", map[string]string{"mail": "canary-param"}, nil); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(out.String(), "canary") {
		t.Fatalf("log contains request or response content: %s", out.String())
	}
	lines, err := tflogtest.MultilineJSONDecode(&out)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, line := range lines {
		var keys []string
		for key := range line {
			if !strings.HasPrefix(key, "@") {
				keys = append(keys, key)
			}
		}
		slices.Sort(keys)
		if strings.Join(keys, ",") != "attempt,duration_ms,error_code,method,status" {
			t.Fatalf("unexpected fields %v", keys)
		}
		got = append(got, strings.TrimSpace(strings.Join([]string{
			line["method"].(string), jsonNumber(line["attempt"]), jsonNumber(line["status"]), jsonNumber(line["error_code"]),
		}, " ")))
	}
	want := []string{"auth 1 200 0", "mail.get 1 200 494", "mail.get 2 200 0"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func jsonNumber(v any) string {
	n, _ := v.(float64)
	return strconv.Itoa(int(n))
}
