// Package provider implements the mailbox.org Terraform provider.
package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/charpand/terraform-provider-mailboxorg/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var _ provider.Provider = &mailboxorgProvider{}

type mailboxorgProvider struct {
	version string
}

type providerModel struct {
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`
	APIKey   types.String `tfsdk:"api_key"`
	BaseURL  types.String `tfsdk:"base_url"`
	Timeout  types.Int64  `tfsdk:"timeout"`

	MaxRetries   types.Int64 `tfsdk:"max_retries"`
	MaxRetryWait types.Int64 `tfsdk:"max_retry_wait"`
}

// New returns a constructor for the provider.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &mailboxorgProvider{version: version}
	}
}

func (p *mailboxorgProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "mailboxorg"
	resp.Version = p.version
}

func (p *mailboxorgProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage mailbox.org through its JSON-RPC API.",
		Attributes: map[string]schema.Attribute{
			"username": schema.StringAttribute{
				Optional:    true,
				Description: "mailbox.org API user. Can also be set with the MAILBOXORG_USERNAME environment variable.",
			},
			"password": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Password of the API user. Can also be set with the MAILBOXORG_PASSWORD environment variable.",
			},
			"api_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "API key, instead of username and password; required for accounts with two-factor " +
					"authentication. Can also be set with the MAILBOXORG_API_KEY environment variable.",
			},
			"base_url": schema.StringAttribute{
				Optional:    true,
				Description: "API endpoint. Defaults to " + client.DefaultBaseURL + ". Can also be set with MAILBOXORG_BASE_URL.",
			},
			"timeout": schema.Int64Attribute{
				Optional:    true,
				Description: "HTTP request timeout in seconds. Defaults to 60. Can also be set with MAILBOXORG_TIMEOUT.",
			},
			"max_retries": schema.Int64Attribute{
				Optional: true,
				Description: "How often a read is sent again after a temporary failure, from 0 to 10. " +
					"Changes are never sent again. Defaults to 3. Can also be set with MAILBOXORG_MAX_RETRIES.",
			},
			"max_retry_wait": schema.Int64Attribute{
				Optional: true,
				Description: "Longest wait before one retry, in seconds, also when the API asks for more. " +
					"Defaults to 30. Can also be set with MAILBOXORG_MAX_RETRY_WAIT.",
			},
		},
	}
}

func (p *mailboxorgProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for name, v := range map[string]interface{ IsUnknown() bool }{
		"username": cfg.Username, "password": cfg.Password, "api_key": cfg.APIKey,
		"base_url": cfg.BaseURL, "timeout": cfg.Timeout,
		"max_retries": cfg.MaxRetries, "max_retry_wait": cfg.MaxRetryWait,
	} {
		if v.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Unknown provider value",
				"The value is not known yet. Set it to a static value or make it known before the provider is configured.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	baseURL := stringOrEnv(cfg.BaseURL, "MAILBOXORG_BASE_URL")

	timeout, timeoutDiags := intSetting(cfg.Timeout, "timeout", "MAILBOXORG_TIMEOUT",
		int64(client.DefaultTimeout/time.Second), 1, 3600)
	retries, retryDiags := intSetting(cfg.MaxRetries, "max_retries", "MAILBOXORG_MAX_RETRIES",
		client.DefaultMaxRetries, 0, 10)
	retryWait, waitDiags := intSetting(cfg.MaxRetryWait, "max_retry_wait", "MAILBOXORG_MAX_RETRY_WAIT",
		int64(client.DefaultMaxRetryWait/time.Second), 1, 3600)
	resp.Diagnostics.Append(timeoutDiags...)
	resp.Diagnostics.Append(retryDiags...)
	resp.Diagnostics.Append(waitDiags...)
	if resp.Diagnostics.HasError() {
		return
	}

	clientCfg, diags := credentials(cfg)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	clientCfg.BaseURL, clientCfg.Timeout = baseURL, time.Duration(timeout)*time.Second
	clientCfg.MaxRetries, clientCfg.MaxRetryWait = int(retries), time.Duration(retryWait)*time.Second

	clientCfg.Observe = logRequest

	// No network call here: the client logs in on first use.
	c, err := client.New(clientCfg)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create mailbox.org client", err.Error())
		return
	}
	resp.DataSourceData = c
	resp.ResourceData = c
}

// logRequest writes a debug line per API request, visible with TF_LOG=DEBUG.
func logRequest(ctx context.Context, request client.Request) {
	tflog.Debug(ctx, "mailbox.org request", map[string]any{
		"method":      request.Method,
		"attempt":     request.Attempt,
		"status":      request.Status,
		"error_code":  request.Code,
		"duration_ms": request.Duration.Milliseconds(),
	})
}

// credentials picks the authentication method. A method set in the
// configuration wins over the environment, so that an alias with its own login
// is not taken over by a variable meant for another one. Two methods at the same
// level are an error: they may belong to different accounts.
func credentials(cfg providerModel) (client.Config, diag.Diagnostics) {
	var diags diag.Diagnostics

	keyConfigured := !cfg.APIKey.IsNull()
	loginConfigured := !cfg.Username.IsNull() || !cfg.Password.IsNull()
	envKey := os.Getenv("MAILBOXORG_API_KEY")
	envLogin := os.Getenv("MAILBOXORG_USERNAME") != "" || os.Getenv("MAILBOXORG_PASSWORD") != ""

	switch {
	case keyConfigured && loginConfigured:
		diags.AddAttributeError(path.Root("api_key"), "Conflicting authentication",
			"Set either api_key or username and password, not both.")
		return client.Config{}, diags
	case !keyConfigured && !loginConfigured && envKey != "" && envLogin:
		diags.AddError("Conflicting authentication",
			"MAILBOXORG_API_KEY and MAILBOXORG_USERNAME or MAILBOXORG_PASSWORD are both set. "+
				"Unset one method, or choose one in the provider configuration.")
		return client.Config{}, diags
	}

	if keyConfigured || (!loginConfigured && envKey != "") {
		key := stringOrEnv(cfg.APIKey, "MAILBOXORG_API_KEY")
		if key == "" {
			diags.AddAttributeError(path.Root("api_key"), "Missing API key", "The api_key attribute is empty.")
		}
		return client.Config{APIKey: key}, diags
	}

	username := stringOrEnv(cfg.Username, "MAILBOXORG_USERNAME")
	password := stringOrEnv(cfg.Password, "MAILBOXORG_PASSWORD")
	if username == "" {
		diags.AddAttributeError(path.Root("username"), "Missing username",
			"Set the username attribute or the MAILBOXORG_USERNAME environment variable, or use an API key (api_key).")
	}
	if password == "" {
		diags.AddAttributeError(path.Root("password"), "Missing password",
			"Set the password attribute or the MAILBOXORG_PASSWORD environment variable, or use an API key (api_key).")
	}
	return client.Config{Username: username, Password: password}, diags
}

// intSetting reads a number from the configuration or else the environment and
// checks that it is between lowest and highest.
func intSetting(v types.Int64, attribute, env string, fallback, lowest, highest int64) (int64, diag.Diagnostics) {
	var diags diag.Diagnostics
	value, source, err := fallback, attribute, error(nil)
	switch {
	case !v.IsNull():
		value = v.ValueInt64()
	case os.Getenv(env) != "":
		source = env
		value, err = strconv.ParseInt(os.Getenv(env), 10, 32)
	}
	if err != nil || value < lowest || value > highest {
		diags.AddError("Invalid "+source, fmt.Sprintf("%s must be a number from %d to %d.", source, lowest, highest))
	}
	return value, diags
}

func stringOrEnv(v types.String, env string) string {
	if !v.IsNull() {
		return v.ValueString()
	}
	return os.Getenv(env)
}

func (p *mailboxorgProvider) Resources(_ context.Context) []func() resource.Resource {
	return nil
}

func (p *mailboxorgProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{NewDomainDataSource, NewDomainsDataSource, NewMailDataSource, NewMailsDataSource, NewDomainSPFDataSource}
}
