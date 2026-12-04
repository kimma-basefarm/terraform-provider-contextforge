// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kimma-basefarm/terraform-provider-contextforge/internal/client"
)

var _ resource.Resource = &SSOProviderResource{}
var _ resource.ResourceWithConfigure = &SSOProviderResource{}
var _ resource.ResourceWithImportState = &SSOProviderResource{}

func NewSSOProviderResource() resource.Resource {
	return &SSOProviderResource{}
}

type SSOProviderResource struct {
	client *client.Client
}

type SSOProviderResourceModel struct {
	ID                 types.String         `tfsdk:"id"`
	Name               types.String         `tfsdk:"name"`
	DisplayName        types.String         `tfsdk:"display_name"`
	ProviderType       types.String         `tfsdk:"provider_type"`
	ClientID           types.String         `tfsdk:"client_id"`
	ClientSecret       types.String         `tfsdk:"client_secret"`
	AuthorizationURL   types.String         `tfsdk:"authorization_url"`
	TokenURL           types.String         `tfsdk:"token_url"`
	UserinfoURL        types.String         `tfsdk:"userinfo_url"`
	Issuer             types.String         `tfsdk:"issuer"`
	JWKSURI            types.String         `tfsdk:"jwks_uri"`
	CACertificate      types.String         `tfsdk:"ca_certificate"`
	Scope              types.String         `tfsdk:"scope"`
	TrustedDomains     types.Set            `tfsdk:"trusted_domains"`
	AutoCreateUsers    types.Bool           `tfsdk:"auto_create_users"`
	TrustedForAPIAuth  types.Bool           `tfsdk:"trusted_for_api_auth"`
	APIAudience        types.String         `tfsdk:"api_audience"`
	IsEnabled          types.Bool           `tfsdk:"is_enabled"`
	ProviderMetadata   jsontypes.Normalized `tfsdk:"provider_metadata"`
	AdoptExisting      types.Bool           `tfsdk:"adopt_existing"`
	DeletionProtection types.Bool           `tfsdk:"deletion_protection"`
	CreatedAt          types.String         `tfsdk:"created_at"`
	UpdatedAt          types.String         `tfsdk:"updated_at"`
}

func (r *SSOProviderResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_provider"
}

func (r *SSOProviderResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an SSO provider in ContextForge. Team mappings are managed separately with `contextforge_sso_team_mapping`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Provider ID (for example `coreidp`). Changing this forces a new resource.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name":              schema.StringAttribute{Required: true, MarkdownDescription: "Provider name."},
			"display_name":      schema.StringAttribute{Required: true, MarkdownDescription: "Provider display name."},
			"provider_type":     schema.StringAttribute{Required: true, MarkdownDescription: "Provider type (`oauth2` or `oidc`)."},
			"client_id":         schema.StringAttribute{Required: true, MarkdownDescription: "OAuth/OIDC client ID."},
			"client_secret":     schema.StringAttribute{Optional: true, Computed: true, Sensitive: true, MarkdownDescription: "OAuth/OIDC client secret. Required on create. It cannot be read back from ContextForge; after import it is null unless supplied here."},
			"authorization_url": schema.StringAttribute{Required: true, MarkdownDescription: "Authorization endpoint."},
			"token_url":         schema.StringAttribute{Required: true, MarkdownDescription: "Token endpoint."},
			"userinfo_url":      schema.StringAttribute{Required: true, MarkdownDescription: "Userinfo endpoint."},
			"issuer":            schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "OIDC issuer."},
			"jwks_uri":          schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "OIDC JWKS URI."},
			"ca_certificate": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "PEM CA bundle for the provider. Only sent when non-empty; newer ContextForge versions support this field.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"scope": schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "OAuth/OIDC scope string. ContextForge defaults to `openid profile email`."},
			"trusted_domains": schema.SetAttribute{
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Trusted email domains.",
			},
			"auto_create_users": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Create users automatically on first login.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"trusted_for_api_auth": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Trust this provider for API bearer-token authentication. Requires `api_audience`.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"api_audience": schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "Expected `aud` claim for API bearer tokens. Required when `trusted_for_api_auth` is true."},
			"is_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether the provider is enabled.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"provider_metadata": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				CustomType:          jsontypes.NormalizedType{},
				MarkdownDescription: "Provider metadata JSON (role mappings, groups claim, default role, etc.).",
			},
			"adopt_existing": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "If true, create adopts an existing provider with the same ID instead of failing. Useful for providers created by environment bootstrap.",
			},
			"deletion_protection": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Prevent Terraform from deleting the SSO provider. Set to false to allow destroy.",
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Creation timestamp.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{Computed: true, MarkdownDescription: "Last update timestamp."},
		},
	}
}

func (r *SSOProviderResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	apiClient, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *client.Client, got: %T", req.ProviderData))
		return
	}
	r.client = apiClient
}

func (r *SSOProviderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan SSOProviderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if plan.ClientSecret.IsNull() || plan.ClientSecret.IsUnknown() || plan.ClientSecret.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(path.Root("client_secret"), "Missing Client Secret", "ContextForge requires a client_secret when creating an SSO provider.")
		return
	}
	if err := validateAPIAudience(plan.TrustedForAPIAuth, plan.APIAudience); err != nil {
		resp.Diagnostics.AddError("Invalid Provider Configuration", err.Error())
		return
	}

	existing, err := r.client.GetSSOProvider(ctx, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to check for an existing SSO provider: %s", err))
		return
	}
	adopt := !plan.AdoptExisting.IsNull() && !plan.AdoptExisting.IsUnknown() && plan.AdoptExisting.ValueBool()
	if existing != nil && !adopt {
		resp.Diagnostics.AddError(
			"SSO Provider Already Exists",
			fmt.Sprintf("SSO provider %q already exists. Import it with `terraform import %s.%s %s`, or set `adopt_existing = true`.", plan.ID.ValueString(), "contextforge_sso_provider", "this", plan.ID.ValueString()),
		)
		return
	}

	payload, diags := buildSSOProviderPayload(ctx, plan, true)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if existing != nil {
		if err := r.client.UpdateSSOProvider(ctx, plan.ID.ValueString(), payload); err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update existing SSO provider: %s", err))
			return
		}
	} else {
		if _, err := r.client.CreateSSOProvider(ctx, payload); err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create SSO provider: %s", err))
			return
		}
	}

	provider, err := r.client.GetSSOProvider(ctx, plan.ID.ValueString())
	if err != nil || provider == nil {
		if err == nil {
			err = fmt.Errorf("provider not found after create")
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read created SSO provider: %s", err))
		return
	}
	r.setState(ctx, provider, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SSOProviderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state SSOProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	provider, err := r.client.GetSSOProvider(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read SSO provider: %s", err))
		return
	}
	if provider == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	r.setState(ctx, provider, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *SSOProviderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state SSOProviderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := validateAPIAudience(plan.TrustedForAPIAuth, plan.APIAudience); err != nil {
		resp.Diagnostics.AddError("Invalid Provider Configuration", err.Error())
		return
	}

	var config SSOProviderResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	payload, diags := buildSSOProviderPayload(ctx, config, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.ClientSecret.IsNull() && !config.ClientSecret.IsUnknown() && config.ClientSecret.ValueString() != "" {
		if state.ClientSecret.IsNull() || state.ClientSecret.ValueString() != config.ClientSecret.ValueString() {
			payload["client_secret"] = config.ClientSecret.ValueString()
		}
	}
	if plan.ClientSecret.IsNull() {
		plan.ClientSecret = state.ClientSecret
	}

	if err := r.client.UpdateSSOProvider(ctx, plan.ID.ValueString(), payload); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update SSO provider: %s", err))
		return
	}

	provider, err := r.client.GetSSOProvider(ctx, plan.ID.ValueString())
	if err != nil || provider == nil {
		if err == nil {
			err = fmt.Errorf("provider not found after update")
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read updated SSO provider: %s", err))
		return
	}
	r.setState(ctx, provider, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SSOProviderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state SSOProviderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.DeletionProtection.IsNull() || state.DeletionProtection.IsUnknown() || state.DeletionProtection.ValueBool() {
		resp.Diagnostics.AddError(
			"SSO Provider Deletion Protected",
			fmt.Sprintf("Refusing to delete SSO provider %q because `deletion_protection` is true. Set it to false to allow deletion.", state.ID.ValueString()),
		)
		return
	}

	if err := r.client.DeleteSSOProvider(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete SSO provider: %s", err))
	}
}

func (r *SSOProviderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *SSOProviderResource) setState(ctx context.Context, provider *client.SSOProvider, data *SSOProviderResourceModel) {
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

	domains, diags := types.SetValueFrom(ctx, types.StringType, provider.TrustedDomains)
	if !diags.HasError() {
		data.TrustedDomains = domains
	}
	// The API never returns the secret. We deliberately do not assign
	// data.ClientSecret here so the plan/state value is preserved.
	if data.DeletionProtection.IsNull() || data.DeletionProtection.IsUnknown() {
		data.DeletionProtection = types.BoolValue(true)
	}
	if data.AdoptExisting.IsNull() || data.AdoptExisting.IsUnknown() {
		data.AdoptExisting = types.BoolValue(false)
	}
}

func buildSSOProviderPayload(ctx context.Context, data SSOProviderResourceModel, includeRequired bool) (map[string]interface{}, diag.Diagnostics) {
	payload := map[string]interface{}{}

	if includeRequired {
		payload["id"] = data.ID.ValueString()
	}
	if includeRequired || isSet(data.Name) {
		payload["name"] = data.Name.ValueString()
	}
	if includeRequired || isSet(data.DisplayName) {
		payload["display_name"] = data.DisplayName.ValueString()
	}
	if includeRequired || isSet(data.ProviderType) {
		payload["provider_type"] = data.ProviderType.ValueString()
	}
	if includeRequired || isSet(data.ClientID) {
		payload["client_id"] = data.ClientID.ValueString()
	}
	if includeRequired || isSet(data.AuthorizationURL) {
		payload["authorization_url"] = data.AuthorizationURL.ValueString()
	}
	if includeRequired || isSet(data.TokenURL) {
		payload["token_url"] = data.TokenURL.ValueString()
	}
	if includeRequired || isSet(data.UserinfoURL) {
		payload["userinfo_url"] = data.UserinfoURL.ValueString()
	}

	if isSet(data.Issuer) {
		payload["issuer"] = data.Issuer.ValueString()
	}
	if isSet(data.JWKSURI) {
		payload["jwks_uri"] = data.JWKSURI.ValueString()
	}
	if isSet(data.CACertificate) && data.CACertificate.ValueString() != "" {
		payload["ca_certificate"] = data.CACertificate.ValueString()
	}
	if isSet(data.Scope) {
		payload["scope"] = data.Scope.ValueString()
	}
	if isSet(data.AutoCreateUsers) {
		payload["auto_create_users"] = data.AutoCreateUsers.ValueBool()
	}
	if isSet(data.TrustedForAPIAuth) {
		payload["trusted_for_api_auth"] = data.TrustedForAPIAuth.ValueBool()
	}
	if isSet(data.APIAudience) {
		payload["api_audience"] = data.APIAudience.ValueString()
	}
	if isSet(data.IsEnabled) {
		payload["is_enabled"] = data.IsEnabled.ValueBool()
	}
	if isSet(data.TrustedDomains) {
		var domains []string
		diags := data.TrustedDomains.ElementsAs(ctx, &domains, false)
		if diags.HasError() {
			return nil, diags
		}
		payload["trusted_domains"] = domains
	}
	if isSet(data.ProviderMetadata) {
		raw := data.ProviderMetadata.ValueString()
		if strings.TrimSpace(raw) == "" {
			raw = "{}"
		}
		var parsed interface{}
		if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
			return nil, diag.Diagnostics{diag.NewErrorDiagnostic("Invalid Provider Metadata", err.Error())}
		}
		payload["provider_metadata"] = parsed
	}
	if includeRequired {
		payload["client_secret"] = data.ClientSecret.ValueString()
	}
	return payload, nil
}

func validateAPIAudience(trusted types.Bool, audience types.String) error {
	if !isSet(trusted) || !trusted.ValueBool() {
		return nil
	}
	if !isSet(audience) || strings.TrimSpace(audience.ValueString()) == "" {
		return fmt.Errorf("api_audience must be set when trusted_for_api_auth is true")
	}
	return nil
}

func isSet(value interface {
	IsNull() bool
	IsUnknown() bool
}) bool {
	return !value.IsNull() && !value.IsUnknown()
}
