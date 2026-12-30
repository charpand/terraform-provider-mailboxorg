package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/charpand/terraform-provider-mailboxorg/internal/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func spfConfig(url string) string {
	return fmt.Sprintf(`
provider "mailboxorg" {
  base_url = %q
  username = "user"
  password = "secret"
}

data "mailboxorg_domain_spf" "this" {
  domain = "example.com"
}
`, url)
}

func TestDomainSPFDataSource(t *testing.T) {
	srv := fakeAPI(t)
	srv.Handle("domain.validate.spf", func(testutils.Call) (any, *testutils.RPCError) {
		return map[string]any{
			"domain": "example.com", "valid": false,
			"spf_should": "v=spf1 include:mailbox.org", "spf_is": "v=spf1 -all",
		}, nil
	})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config: spfConfig(srv.URL),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.mailboxorg_domain_spf.this", "id", "example.com"),
				resource.TestCheckResourceAttr("data.mailboxorg_domain_spf.this", "valid", "false"),
				resource.TestCheckResourceAttr("data.mailboxorg_domain_spf.this", "spf_should", "v=spf1 include:mailbox.org"),
				resource.TestCheckResourceAttr("data.mailboxorg_domain_spf.this", "spf_is", "v=spf1 -all"),
			),
		}},
	})
}

func TestDomainSPFDataSourceExplainsNoPermission(t *testing.T) {
	srv := fakeAPI(t)
	srv.Handle("domain.validate.spf", func(testutils.Call) (any, *testutils.RPCError) {
		return nil, &testutils.RPCError{Code: 8, Message: "no permission"}
	})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config:      spfConfig(srv.URL),
			ExpectError: regexp.MustCompile(`(?s)Domain not found or not\s+manageable`),
		}},
	})
}

func TestDomainSPFDataSourceWithoutCurrentRecord(t *testing.T) {
	srv := fakeAPI(t)
	srv.Handle("domain.validate.spf", func(testutils.Call) (any, *testutils.RPCError) {
		return map[string]any{"domain": "example.com", "valid": true, "spf_should": "v=spf1 include:mailbox.org"}, nil
	})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6Factories,
		Steps: []resource.TestStep{{
			Config: spfConfig(srv.URL),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.mailboxorg_domain_spf.this", "valid", "true"),
				resource.TestCheckNoResourceAttr("data.mailboxorg_domain_spf.this", "spf_is"),
			),
		}},
	})
}
