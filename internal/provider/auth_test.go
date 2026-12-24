package provider_test

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/charpand/terraform-provider-mailboxorg/internal/provider"
	"github.com/charpand/terraform-provider-mailboxorg/internal/testutils"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const canaryKey = "fake-api-key"

// authEnv sets all three credential variables, so that the caller's own
// environment cannot change the outcome.
func authEnv(t *testing.T, user, password, key string) {
	t.Helper()
	t.Setenv("MAILBOXORG_USERNAME", user)
	t.Setenv("MAILBOXORG_PASSWORD", password)
	t.Setenv("MAILBOXORG_API_KEY", key)
}

func authConfig(url, attributes string) string {
	return fmt.Sprintf(`
provider "mailboxorg" {
  base_url = %q
  %s
}

data "mailboxorg_domain" "this" { domain = "example.com" }
`, url, attributes)
}

// notInState fails when a value is stored anywhere in the state.
func notInState(secret string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, module := range s.Modules {
			for name, res := range module.Resources {
				for attribute, value := range res.Primary.Attributes {
					if strings.Contains(value, secret) {
						return errors.New("secret in state: " + name + "." + attribute)
					}
				}
			}
		}
		return nil
	}
}

func TestAuthenticationMethod(t *testing.T) {
	login := `username = "user"
  password = "secret"`
	key := fmt.Sprintf(`api_key = %q`, canaryKey)

	tests := []struct {
		name                  string
		attributes            string
		user, password, envAK string
		wantKey               string
	}{
		{name: "key in configuration", attributes: key, wantKey: canaryKey},
		{name: "key in environment", envAK: canaryKey, wantKey: canaryKey},
		{name: "configured key beats environment login", attributes: key, user: "env-user", password: "env-secret", wantKey: canaryKey},
		{name: "configured login beats environment key", attributes: login, envAK: canaryKey},
		{name: "configured username completed from environment", attributes: `username = "user"`, password: "env-secret", envAK: canaryKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := fakeAPI(t)
			authEnv(t, tt.user, tt.password, tt.envAK)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6Factories,
				Steps: []resource.TestStep{{
					Config: authConfig(srv.URL, tt.attributes),
					Check:  notInState(canaryKey),
				}},
			})
			for _, call := range srv.Calls() {
				if call.APIKey != tt.wantKey {
					t.Fatalf("%s: wrong API key header", call.Method)
				}
				if tt.wantKey != "" && (call.Method == "auth" || call.Session != "") {
					t.Fatalf("%s: a login or session was used with an API key", call.Method)
				}
				if tt.wantKey == "" && call.Method != "auth" && call.Session == "" {
					t.Fatalf("%s: no session", call.Method)
				}
			}
		})
	}
}

func TestAuthenticationErrors(t *testing.T) {
	tests := []struct {
		name                  string
		attributes            string
		user, password, envAK string
		want                  string
	}{
		{name: "both configured", attributes: `api_key = "k"
  username = "user"`, want: "Conflicting authentication"},
		{name: "both in environment", user: "env-user", envAK: canaryKey, want: "Conflicting authentication"},
		{name: "empty key", attributes: `api_key = ""`, want: "Missing API key"},
		{name: "nothing set", want: "use an API key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := fakeAPI(t)
			authEnv(t, tt.user, tt.password, tt.envAK)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6Factories,
				Steps: []resource.TestStep{{
					Config:      authConfig(srv.URL, tt.attributes),
					ExpectError: regexp.MustCompile(strings.ReplaceAll(tt.want, " ", `\s+`)),
				}},
			})
			if len(srv.Calls()) != 0 {
				t.Fatal("no request may be sent")
			}
		})
	}
}

// The test harness serves all aliases of a provider from one instance, unlike
// Terraform, so the second login is registered under a name of its own.
func TestProviderInstancesMixAuthenticationMethods(t *testing.T) {
	srv := fakeAPI(t)
	authEnv(t, "", "", "")
	factory := func() (tfprotov6.ProviderServer, error) {
		return providerserver.NewProtocol6WithError(provider.New("test")())()
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"mailboxorg": factory, "mailboxorgkey": factory,
		},
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
provider "mailboxorg" {
  base_url = %[1]q
  username = "user"
  password = "secret"
}

provider "mailboxorgkey" {
  base_url = %[1]q
  api_key  = %[2]q
}

data "mailboxorg_domain" "login" { domain = "example.com" }

data "mailboxorg_domain" "key" {
  provider = mailboxorgkey
  domain   = "example.com"
}
`, srv.URL, canaryKey),
		}},
	})
	var withKey, withSession int
	for _, call := range srv.Calls() {
		switch {
		case call.APIKey != "" && call.Session != "":
			t.Fatalf("%s: credentials of two providers in one request", call.Method)
		case call.APIKey != "":
			withKey++
		case call.Session != "":
			withSession++
		}
	}
	if withKey == 0 || withSession == 0 {
		t.Fatalf("want requests from both providers, got %d with a key and %d with a session", withKey, withSession)
	}
}

func TestDataSourceRetriesATemporaryFailure(t *testing.T) {
	srv := fakeAPI(t)
	authEnv(t, "", "", "")
	var reads atomic.Int32
	srv.Handle("domain.get", func(testutils.Call) (any, *testutils.RPCError) {
		if reads.Add(1) == 1 {
			return nil, &testutils.RPCError{Code: 494, Message: "unavailable"}
		}
		return map[string]any{"domain": "example.com"}, nil
	})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config: authConfig(srv.URL, fmt.Sprintf(`api_key = %q
  max_retry_wait = 1`, canaryKey)),
		}},
	})
	if reads.Load() < 2 {
		t.Fatal("the read was not retried")
	}
}
