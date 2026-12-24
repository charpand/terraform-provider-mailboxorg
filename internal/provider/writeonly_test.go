package provider

// The provider has no resource with a secret yet. These tests prove the
// write-only pattern with a resource that only exists here.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charpand/terraform-provider-mailboxorg/internal/client"
	"github.com/charpand/terraform-provider-mailboxorg/internal/testutils"
	"github.com/hashicorp/go-version"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	helper "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const secretType = "mailboxorg_test_secret"

// secretProvider is the real provider plus the test resource.
type secretProvider struct{ mailboxorgProvider }

func (p *secretProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource { return &secretResource{} }}
}

type secretResource struct{ client *client.Client }

type secretModel struct {
	ID                types.String `tfsdk:"id"`
	PasswordWO        types.String `tfsdk:"password_wo"`
	PasswordWOVersion types.Int64  `tfsdk:"password_wo_version"`
}

func (r *secretResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = secretType
}

func (r *secretResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Attributes: map[string]schema.Attribute{
		"id": schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
		"password_wo": schema.StringAttribute{
			Optional: true, Sensitive: true, WriteOnly: true,
		},
		"password_wo_version": schema.Int64Attribute{Optional: true},
	}}
}

func (r *secretResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*client.Client); ok {
		r.client = c
	}
}

func (r *secretResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg secretModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	resp.Diagnostics.Append(requireSecretVersion(cfg.PasswordWO, cfg.PasswordWOVersion, "password_wo")...)
}

func (r *secretResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, cfg secretModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	// Write-only values are null in the plan; only the configuration has them.
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	params := map[string]string{"id": plan.ID.ValueString()}
	if !cfg.PasswordWO.IsNull() {
		params["password"] = cfg.PasswordWO.ValueString()
	}
	if err := r.client.Mutate(ctx, "test.create", params, nil); err != nil {
		resp.Diagnostics.AddError("Unable to create", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *secretResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state secretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if err := r.client.Read(ctx, "test.get", map[string]string{"id": state.ID.ValueString()}, nil); err != nil {
		resp.Diagnostics.AddError("Unable to read", err.Error())
	}
}

func (r *secretResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var prior, plan, cfg secretModel
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if secretVersionChanged(prior.PasswordWOVersion, plan.PasswordWOVersion) && !cfg.PasswordWO.IsNull() {
		params := map[string]string{"id": plan.ID.ValueString(), "password": cfg.PasswordWO.ValueString()}
		if err := r.client.Mutate(ctx, "test.set", params, nil); err != nil {
			// The prior state stays, so the version still differs next time.
			resp.Diagnostics.AddError("Unable to set the password", err.Error())
			return
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *secretResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {}

func (r *secretResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.Set(ctx, &secretModel{ID: types.StringValue(req.ID)})...)
}

func newSecretProvider() (tfprotov6.ProviderServer, error) {
	return providerserver.NewProtocol6WithError(&secretProvider{mailboxorgProvider{version: "test"}})()
}

var secretFactories = map[string]func() (tfprotov6.ProviderServer, error){"mailboxorg": newSecretProvider}

func secretAPI(t *testing.T) *testutils.FakeServer {
	t.Helper()
	srv := testutils.NewFakeServer(t)
	srv.Handle("auth", func(testutils.Call) (any, *testutils.RPCError) {
		return map[string]string{"session": "s", "level": "account"}, nil
	})
	for _, m := range []string{"test.create", "test.get", "test.set"} {
		srv.Handle(m, func(testutils.Call) (any, *testutils.RPCError) { return true, nil })
	}
	return srv
}

// sentPasswords lists "method password" for every call that carried one.
func sentPasswords(t *testing.T, srv *testutils.FakeServer) string {
	t.Helper()
	var sent []string
	for _, call := range srv.Calls() {
		var params map[string]string
		if call.Method == "auth" || json.Unmarshal(call.Params, &params) != nil || params["password"] == "" {
			continue
		}
		sent = append(sent, call.Method+" "+params["password"])
	}
	return strings.Join(sent, ", ")
}

func secretConfig(url, attributes string) string {
	return fmt.Sprintf(`
provider "mailboxorg" {
  base_url = %q
  username = "user"
  password = "secret"
}

resource %q "this" {
  id = "a"
%s
}
`, url, secretType, attributes)
}

func password(value string, version int) string {
	return fmt.Sprintf("password_wo = %q\npassword_wo_version = %d", value, version)
}

var writeOnlySupported = []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)}

func expectSent(t *testing.T, srv *testutils.FakeServer, want string) helper.TestCheckFunc {
	return func(state *terraform.State) error {
		if got := sentPasswords(t, srv); got != want {
			return fmt.Errorf("passwords sent = %q, want %q", got, want)
		}
		return helper.TestCheckNoResourceAttr(secretType+".this", "password_wo")(state)
	}
}

func TestWriteOnlySentOnCreateAndVersionChangeOnly(t *testing.T) {
	srv := secretAPI(t)
	helper.UnitTest(t, helper.TestCase{
		TerraformVersionChecks:   writeOnlySupported,
		ProtoV6ProviderFactories: secretFactories,
		Steps: []helper.TestStep{
			{Config: secretConfig(srv.URL, password("one", 1)), Check: expectSent(t, srv, "test.create one")},
			{Config: secretConfig(srv.URL, password("one", 1)), Check: expectSent(t, srv, "test.create one")},
			// A new value alone changes nothing.
			{Config: secretConfig(srv.URL, password("two", 1)), Check: expectSent(t, srv, "test.create one")},
			{Config: secretConfig(srv.URL, password("two", 2)), Check: expectSent(t, srv, "test.create one, test.set two")},
		},
	})
}

func TestWriteOnlyNotSentAfterImport(t *testing.T) {
	srv := secretAPI(t)
	helper.UnitTest(t, helper.TestCase{
		TerraformVersionChecks:   writeOnlySupported,
		ProtoV6ProviderFactories: secretFactories,
		Steps: []helper.TestStep{
			{
				Config: secretConfig(srv.URL, password("one", 1)), ResourceName: secretType + ".this",
				ImportState: true, ImportStateId: "a", ImportStatePersist: true,
			},
			{Config: secretConfig(srv.URL, password("one", 1)), Check: expectSent(t, srv, "")},
			{Config: secretConfig(srv.URL, password("two", 2)), Check: expectSent(t, srv, "test.set two")},
		},
	})
}

func TestWriteOnlyNeedsVersion(t *testing.T) {
	srv := secretAPI(t)
	helper.UnitTest(t, helper.TestCase{
		TerraformVersionChecks:   writeOnlySupported,
		ProtoV6ProviderFactories: secretFactories,
		Steps: []helper.TestStep{{
			Config:      secretConfig(srv.URL, `password_wo = "one"`),
			ExpectError: regexp.MustCompile(`Missing secret version`),
		}},
	})
}

func TestWriteOnlyRejectedByOldClients(t *testing.T) {
	srv := secretAPI(t)
	helper.UnitTest(t, helper.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipAbove(version.Must(version.NewVersion("1.10.999")))},
		ProtoV6ProviderFactories: secretFactories,
		Steps: []helper.TestStep{{
			Config:      secretConfig(srv.URL, password("one", 1)),
			ExpectError: regexp.MustCompile(`(?i)write-only\s+attribute`),
		}},
	})
}
