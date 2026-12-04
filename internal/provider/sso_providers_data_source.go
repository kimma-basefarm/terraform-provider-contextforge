// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/kimma-basefarm/terraform-provider-contextforge/internal/client"
)

var _ datasource.DataSource = &SSOProvidersDataSource{}

func NewSSOProvidersDataSource() datasource.DataSource {
	return &SSOProvidersDataSource{}
}

// SSOProvidersDataSource lists SSO providers from the ContextForge admin API.
type SSOProvidersDataSource struct {
	client *client.Client
}

type SSOProvidersDataSourceModel struct {
	EnabledOnly types.Bool             `tfsdk:"enabled_only"`
	Providers   []SSOProviderItemModel `tfsdk:"providers"`
	ID          types.String           `tfsdk:"id"`
}

type SSOProviderItemModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	DisplayName       types.String `tfsdk:"display_name"`
	ProviderType      types.String `tfsdk:"provider_type"`
	IsEnabled         types.Bool   `tfsdk:"is_enabled"`
	TrustedDomains    types.List   `tfsdk:"trusted_domains"`
	AutoCreateUsers   types.Bool   `tfsdk:"auto_create_users"`
	TrustedForAPIAuth types.Bool   `tfsdk:"trusted_for_api_auth"`
	APIAudience       types.String `tfsdk:"api_audience"`
	CreatedAt         types.String `tfsdk:"created_at"`
	UpdatedAt         types.String `tfsdk:"updated_at"`
}

func (d *SSOProvidersDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_providers"
}

func (d *SSOProvidersDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists all configured SSO providers, including disabled providers.",
		Attributes: map[string]schema.Attribute{
			"enabled_only": schema.BoolAttribute{
				MarkdownDescription: "Only return enabled providers. Defaults to `false`.",
				Optional:            true,
			},
			"providers": schema.ListNestedAttribute{
				MarkdownDescription: "Configured SSO providers. The admin list endpoint does not include team mappings; use `contextforge_sso_provider` for full details.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                   schema.StringAttribute{Computed: true, MarkdownDescription: "Provider ID."},
						"name":                 schema.StringAttribute{Computed: true, MarkdownDescription: "Provider name."},
						"display_name":         schema.StringAttribute{Computed: true, MarkdownDescription: "Provider display name."},
						"provider_type":        schema.StringAttribute{Computed: true, MarkdownDescription: "Provider type (`oauth2` or `oidc`)."},
						"is_enabled":           schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the provider is enabled."},
						"trusted_domains":      schema.ListAttribute{Computed: true, ElementType: types.StringType, MarkdownDescription: "Trusted email domains."},
						"auto_create_users":    schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether users are created automatically on first login."},
						"trusted_for_api_auth": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the provider is trusted for API bearer-token authentication."},
						"api_audience":         schema.StringAttribute{Computed: true, MarkdownDescription: "Expected audience for API bearer tokens."},
						"created_at":           schema.StringAttribute{Computed: true, MarkdownDescription: "Creation timestamp."},
						"updated_at":           schema.StringAttribute{Computed: true, MarkdownDescription: "Last update timestamp."},
					},
				},
			},
			"id": schema.StringAttribute{Computed: true, MarkdownDescription: "Placeholder identifier."},
		},
	}
}

func (d *SSOProvidersDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	apiClient, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData))
		return
	}
	d.client = apiClient
}

func (d *SSOProvidersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data SSOProvidersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	providers, err := d.client.ListSSOProviders(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list SSO providers: %s", err))
		return
	}

	enabledOnly := false
	if !data.EnabledOnly.IsNull() && !data.EnabledOnly.IsUnknown() {
		enabledOnly = data.EnabledOnly.ValueBool()
	}

	items := make([]SSOProviderItemModel, 0, len(providers))
	for _, p := range providers {
		if enabledOnly && !p.IsEnabled {
			continue
		}
		item := SSOProviderItemModel{
			ID:                types.StringValue(p.ID),
			Name:              types.StringValue(p.Name),
			DisplayName:       types.StringValue(p.DisplayName),
			ProviderType:      types.StringValue(p.ProviderType),
			IsEnabled:         types.BoolValue(p.IsEnabled),
			AutoCreateUsers:   types.BoolValue(p.AutoCreateUsers),
			TrustedForAPIAuth: types.BoolValue(p.TrustedForAPIAuth),
			CreatedAt:         types.StringValue(p.CreatedAt),
			UpdatedAt:         types.StringValue(p.UpdatedAt),
			APIAudience:       types.StringNull(),
		}
		if p.APIAudience != nil {
			item.APIAudience = types.StringValue(*p.APIAudience)
		}
		domains, diags := types.ListValueFrom(ctx, types.StringType, p.TrustedDomains)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		item.TrustedDomains = domains
		items = append(items, item)
	}

	data.Providers = items
	data.ID = types.StringValue("sso_providers")
	tflog.Trace(ctx, "read SSO providers data source")
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
