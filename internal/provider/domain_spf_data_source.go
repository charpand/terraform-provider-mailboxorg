package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/charpand/terraform-provider-mailboxorg/internal/client"
	"github.com/charpand/terraform-provider-mailboxorg/internal/client/domains"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &domainSPFDataSource{}

// NewDomainSPFDataSource returns the mailboxorg_domain_spf data source.
func NewDomainSPFDataSource() datasource.DataSource {
	return &domainSPFDataSource{}
}

type domainSPFDataSource struct {
	client *client.Client
}

type domainSPFModel struct {
	ID        types.String `tfsdk:"id"`
	Domain    types.String `tfsdk:"domain"`
	Valid     types.Bool   `tfsdk:"valid"`
	SPFShould types.String `tfsdk:"spf_should"`
	SPFIs     types.String `tfsdk:"spf_is"`
}

func (d *domainSPFDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain_spf"
}

func (d *domainSPFDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Checks the SPF record of a domain (`domain.validate.spf`). " +
			"It does not verify ownership of the domain and does not check MX or DKIM records.",
		Attributes: map[string]schema.Attribute{
			"id":         schema.StringAttribute{Computed: true, Description: "The domain name."},
			"domain":     schema.StringAttribute{Required: true, Description: "The domain name to check."},
			"valid":      schema.BoolAttribute{Computed: true, Description: "Whether mailbox.org considers the SPF record valid."},
			"spf_should": schema.StringAttribute{Computed: true, Description: "SPF string that mailbox.org expects."},
			"spf_is":     schema.StringAttribute{Computed: true, Description: "SPF entry that the domain has. Null when the API does not return it, as seen for a valid record."},
		},
	}
}

func (d *domainSPFDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T.", req.ProviderData))
		return
	}
	d.client = c
}

func (d *domainSPFDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state domainSPFModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	res, err := domains.ValidateSPF(ctx, d.client, state.Domain.ValueString())
	var apiErr *client.APIError
	if errors.As(err, &apiErr) && apiErr.Code == 8 {
		resp.Diagnostics.AddError("Domain not found or not manageable", err.Error())
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to check the SPF record", err.Error())
		return
	}

	state.ID = state.Domain
	state.Valid = types.BoolValue(bool(res.Valid))
	state.SPFShould = types.StringValue(string(res.SPFShould))
	state.SPFIs = types.StringPointerValue((*string)(res.SPFIs))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
