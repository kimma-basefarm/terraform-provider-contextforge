// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/kimma-basefarm/terraform-provider-contextforge/internal/client"
)

var _ datasource.DataSource = &SSOProviderDataSource{}

func NewSSOProviderDataSource() datasource.DataSource {
	return &SSOProviderDataSource{}
}

type SSOProviderDataSource struct {
	client *client.Client
}

type SSOProviderDataSourceModel struct {
	ID                types.String         `tfsdk:"id"`
	Name              types.String         `tfsdk:"name"`
	DisplayName       types.String         `tfsdk:"display_name"`
	ProviderType      types.String         `tfsdk:"provider_type"`
	ClientID          types.String         `tfsdk:"client_id"`
	AuthorizationURL  types.String         `tfsdk:"authorization_url"`
	TokenURL          types.String         `tfsdk:"token_url"`
	UserinfoURL       types.String         `tfsdk:"userinfo_url"`
	Issuer            types.String         `tfsdk:"issuer"`
	JWKSURI           types.String         `tfsdk:"jwks_uri"`
	CACertificate     types.String         `tfsdk:"ca_certificate"`
	Scope             types.String         `tfsdk:"scope"`
	TrustedDomains    types.List           `tfsdk:"trusted_domains"`
	AutoCreateUsers   types.Bool           `tfsdk:"auto_create_users"`
	TrustedForAPIAuth types.Bool           `tfsdk:"trusted_for_api_auth"`
	APIAudience       types.String         `tfsdk:"api_audience"`
	IsEnabled         types.Bool           `tfsdk:"is_enabled"`
	TeamMapping       []TeamMappingEntry   `tfsdk:"team_mapping"`
	TeamMappingJSON   jsontypes.Normalized `tfsdk:"team_mapping_json"`
	ProviderMetadata  jsontypes.Normalized `tfsdk:"provider_metadata"`
	CreatedAt         types.String         `tfsdk:"created_at"`
	UpdatedAt         types.String         `tfsdk:"updated_at"`
}

type TeamMappingEntry struct {
	Group  types.String `tfsdk:"group"`
	TeamID types.String `tfsdk:"team_id"`
	Role   types.String `tfsdk:"role"`
}

func (d *SSOProviderDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_provider"
}

func (d *SSOProviderDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads a single SSO provider from the ContextForge admin API, including its team mappings and provider metadata.",
		Attributes: map[string]schema.Attribute{
			"id":                schema.StringAttribute{Required: true, MarkdownDescription: "Provider ID (for example `coreidp`)."},
			"name":              schema.StringAttribute{Computed: true, MarkdownDescription: "Provider name."},
			"display_name":      schema.StringAttribute{Computed: true, MarkdownDescription: "Provider display name."},
			"provider_type":     schema.StringAttribute{Computed: true, MarkdownDescription: "Provider type (`oauth2` or `oidc`)."},
			"client_id":         schema.StringAttribute{Computed: true, MarkdownDescription: "OAuth/OIDC client ID."},
			"authorization_url": schema.StringAttribute{Computed: true, MarkdownDescription: "Authorization endpoint."},
			"token_url":         schema.StringAttribute{Computed: true, MarkdownDescription: "Token endpoint."},
			"userinfo_url":      schema.StringAttribute{Computed: true, MarkdownDescription: "Userinfo endpoint."},
			"issuer":            schema.StringAttribute{Computed: true, MarkdownDescription: "OIDC issuer."},
			"jwks_uri":          schema.StringAttribute{Computed: true, MarkdownDescription: "OIDC JWKS URI."},
			"ca_certificate":    schema.StringAttribute{Computed: true, MarkdownDescription: "CA certificate configured for this provider, if supported by the gateway."},
			"scope":             schema.StringAttribute{Computed: true, MarkdownDescription: "OAuth/OIDC scope string."},
			"trusted_domains": schema.ListAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Trusted email domains.",
			},
			"auto_create_users":    schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether users are created automatically on first login."},
			"trusted_for_api_auth": schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the provider is trusted for API bearer-token authentication."},
			"api_audience":         schema.StringAttribute{Computed: true, MarkdownDescription: "Expected audience for API bearer tokens."},
			"is_enabled":           schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the provider is enabled."},
			"team_mapping": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "IdP group → gateway team mappings.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"group":   schema.StringAttribute{Computed: true, MarkdownDescription: "IdP group name (the `groups` claim value)."},
						"team_id": schema.StringAttribute{Computed: true, MarkdownDescription: "Gateway team UUID."},
						"role":    schema.StringAttribute{Computed: true, MarkdownDescription: "Team role (`owner` or `member`)."},
					},
				},
			},
			"team_mapping_json": schema.StringAttribute{
				Computed:            true,
				CustomType:          jsontypes.NormalizedType{},
				MarkdownDescription: "Raw `team_mapping` JSON, preserving keys unknown to this provider.",
			},
			"provider_metadata": schema.StringAttribute{
				Computed:            true,
				CustomType:          jsontypes.NormalizedType{},
				MarkdownDescription: "Raw provider metadata JSON (role mappings, groups claim, etc.).",
			},
			"created_at": schema.StringAttribute{Computed: true, MarkdownDescription: "Creation timestamp."},
			"updated_at": schema.StringAttribute{Computed: true, MarkdownDescription: "Last update timestamp."},
		},
	}
}

func (d *SSOProviderDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *SSOProviderDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data SSOProviderDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	provider, err := d.client.GetSSOProvider(ctx, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read SSO provider %q: %s", data.ID.ValueString(), err))
		return
	}
	if provider == nil {
		resp.Diagnostics.AddError("SSO Provider Not Found", fmt.Sprintf("SSO provider %q was not found", data.ID.ValueString()))
		return
	}

	data.ID = types.StringValue(provider.ID)
	data.Name = types.StringValue(provider.Name)
	data.DisplayName = types.StringValue(provider.DisplayName)
	data.ProviderType = types.StringValue(provider.ProviderType)
	data.ClientID = types.StringValue(provider.ClientID)
	data.AuthorizationURL = types.StringValue(provider.AuthorizationURL)
	data.TokenURL = types.StringValue(provider.TokenURL)
	data.UserinfoURL = types.StringValue(provider.UserinfoURL)
	data.Issuer = types.StringPointerValue(provider.Issuer)
	data.JWKSURI = types.StringPointerValue(provider.JWKSURI)
	data.CACertificate = types.StringPointerValue(provider.CACertificate)
	data.Scope = types.StringValue(provider.Scope)
	data.AutoCreateUsers = types.BoolValue(provider.AutoCreateUsers)
	data.TrustedForAPIAuth = types.BoolValue(provider.TrustedForAPIAuth)
	data.APIAudience = types.StringPointerValue(provider.APIAudience)
	data.IsEnabled = types.BoolValue(provider.IsEnabled)
	data.CreatedAt = types.StringValue(provider.CreatedAt)
	data.UpdatedAt = types.StringValue(provider.UpdatedAt)
	data.ProviderMetadata = jsontypes.NewNormalizedValue(normalizeJSON(provider.ProviderMetadata))

	domains, diags := types.ListValueFrom(ctx, types.StringType, provider.TrustedDomains)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.TrustedDomains = domains

	rawMapping, err := json.Marshal(provider.TeamMapping)
	if err != nil {
		resp.Diagnostics.AddError("Serialization Error", fmt.Sprintf("Unable to serialize team_mapping: %s", err))
		return
	}
	data.TeamMappingJSON = jsontypes.NewNormalizedValue(string(rawMapping))

	groupNames := make([]string, 0, len(provider.TeamMapping))
	for group := range provider.TeamMapping {
		groupNames = append(groupNames, group)
	}
	sort.Strings(groupNames)
	data.TeamMapping = make([]TeamMappingEntry, 0, len(groupNames))
	for _, group := range groupNames {
		teamID, role := decodeTeamMapping(provider.TeamMapping[group])
		data.TeamMapping = append(data.TeamMapping, TeamMappingEntry{
			Group:  types.StringValue(group),
			TeamID: types.StringValue(teamID),
			Role:   types.StringValue(role),
		})
	}

	tflog.Trace(ctx, "read SSO provider data source")
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func normalizeJSON(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return "{}"
	}
	return string(raw)
}

func decodeTeamMapping(raw json.RawMessage) (string, string) {
	var entry struct {
		TeamID string `json:"team_id"`
		ID     string `json:"id"`
		Role   string `json:"role"`
	}
	if err := json.Unmarshal(raw, &entry); err == nil {
		teamID := entry.TeamID
		if teamID == "" {
			teamID = entry.ID
		}
		role := entry.Role
		if role != "owner" && role != "member" {
			role = "member"
		}
		return teamID, role
	}

	var legacy string
	if err := json.Unmarshal(raw, &legacy); err == nil {
		return legacy, "member"
	}
	return "", "member"
}
