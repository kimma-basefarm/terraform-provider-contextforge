// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kimma-basefarm/terraform-provider-contextforge/internal/client"
)

// Ensure ContextForgeProvider satisfies various provider interfaces.
var _ provider.Provider = &ContextForgeProvider{}
var _ provider.ProviderWithFunctions = &ContextForgeProvider{}
var _ provider.ProviderWithEphemeralResources = &ContextForgeProvider{}
var _ provider.ProviderWithActions = &ContextForgeProvider{}

// ContextForgeProvider defines the provider implementation.
type ContextForgeProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// ContextForgeProviderModel describes the provider data model.
type ContextForgeProviderModel struct {
	Endpoint           types.String `tfsdk:"endpoint"`
	Token              types.String `tfsdk:"token"`
	BearerToken        types.String `tfsdk:"bearer_token"`
	Email              types.String `tfsdk:"email"`
	Password           types.String `tfsdk:"password"`
	CACert             types.String `tfsdk:"ca_cert"`
	InsecureSkipVerify types.Bool   `tfsdk:"insecure_skip_verify"`
	Timeout            types.String `tfsdk:"timeout"`
}

func (p *ContextForgeProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "contextforge"
	resp.Version = p.version
}

func (p *ContextForgeProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The ContextForge provider manages resources on a ContextForge MCP Gateway instance.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "ContextForge MCP Gateway endpoint URL. The URL may include a path (for example `https://gateway.example.com/v1`). Can also be set with the `CONTEXTFORGE_ENDPOINT` environment variable. Defaults to `http://localhost:4444`.",
				Optional:            true,
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "JWT bearer token for authenticating with the MCP Gateway API. Can also be set with the `CONTEXTFORGE_TOKEN` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"bearer_token": schema.StringAttribute{
				MarkdownDescription: "Deprecated alias for `token`.",
				Optional:            true,
				Sensitive:           true,
				DeprecationMessage:  "Use `token` instead.",
			},
			"email": schema.StringAttribute{
				MarkdownDescription: "Email address for the break-glass local administrator. When `token` is not set, the provider logs in with `POST /auth/login`. Can also be set with the `CONTEXTFORGE_EMAIL` environment variable.",
				Optional:            true,
			},
			"password": schema.StringAttribute{
				MarkdownDescription: "Password for the break-glass local administrator. Can also be set with the `CONTEXTFORGE_PASSWORD` environment variable.",
				Optional:            true,
				Sensitive:           true,
			},
			"ca_cert": schema.StringAttribute{
				MarkdownDescription: "Optional PEM CA bundle used to verify the ContextForge endpoint. Can also be set with the `CONTEXTFORGE_CA_CERT` environment variable.",
				Optional:            true,
			},
			"insecure_skip_verify": schema.BoolAttribute{
				MarkdownDescription: "Skip TLS verification of the ContextForge endpoint. Prefer `ca_cert`; this is unsafe and should only be used for local testing.",
				Optional:            true,
			},
			"timeout": schema.StringAttribute{
				MarkdownDescription: "HTTP request timeout (Go duration syntax), for example `30s` or `2m`. Defaults to `30s`.",
				Optional:            true,
			},
		},
	}
}

func (p *ContextForgeProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data ContextForgeProviderModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := "http://localhost:4444"
	if !data.Endpoint.IsNull() && !data.Endpoint.IsUnknown() {
		endpoint = data.Endpoint.ValueString()
	} else if v := os.Getenv("CONTEXTFORGE_ENDPOINT"); v != "" {
		endpoint = v
	}

	token := ""
	if !data.Token.IsNull() && !data.Token.IsUnknown() {
		token = data.Token.ValueString()
	} else if !data.BearerToken.IsNull() && !data.BearerToken.IsUnknown() {
		token = data.BearerToken.ValueString()
	} else if v := os.Getenv("CONTEXTFORGE_TOKEN"); v != "" {
		token = v
	} else if v := os.Getenv("MCPGATEWAY_BEARER_TOKEN"); v != "" {
		token = v
	}

	email := ""
	if !data.Email.IsNull() && !data.Email.IsUnknown() {
		email = data.Email.ValueString()
	} else if v := os.Getenv("CONTEXTFORGE_EMAIL"); v != "" {
		email = v
	}

	password := ""
	if !data.Password.IsNull() && !data.Password.IsUnknown() {
		password = data.Password.ValueString()
	} else if v := os.Getenv("CONTEXTFORGE_PASSWORD"); v != "" {
		password = v
	}

	caCert := ""
	if !data.CACert.IsNull() && !data.CACert.IsUnknown() {
		caCert = data.CACert.ValueString()
	} else if v := os.Getenv("CONTEXTFORGE_CA_CERT"); v != "" {
		caCert = v
	}

	insecureSkipVerify := false
	if !data.InsecureSkipVerify.IsNull() && !data.InsecureSkipVerify.IsUnknown() {
		insecureSkipVerify = data.InsecureSkipVerify.ValueBool()
	}

	timeout := 30 * time.Second
	if !data.Timeout.IsNull() && !data.Timeout.IsUnknown() {
		parsed, err := time.ParseDuration(data.Timeout.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("timeout"),
				"Invalid Timeout",
				"The timeout must be a valid Go duration such as `30s` or `2m`.",
			)
			return
		}
		timeout = parsed
	}

	apiClient, err := client.NewClientWithConfig(client.Config{
		BaseURL:            endpoint,
		BearerToken:        token,
		Email:              email,
		Password:           password,
		CACert:             caCert,
		InsecureSkipVerify: insecureSkipVerify,
		Timeout:            timeout,
		UserAgent:          "terraform-provider-contextforge/" + p.version,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create ContextForge Client", err.Error())
		return
	}

	resp.DataSourceData = apiClient
	resp.ResourceData = apiClient
}

func (p *ContextForgeProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewExampleResource,
		NewGatewayResource,
		NewServerResource,
		NewToolResource,
		NewMCPResourceResource,
		NewPromptResource,
		NewRootResource,
		NewSSOProviderResource,
		NewSSOTeamMappingResource,
	}
}

func (p *ContextForgeProvider) EphemeralResources(ctx context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{
		NewExampleEphemeralResource,
	}
}

func (p *ContextForgeProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewExampleDataSource,
		NewHealthDataSource,
		NewServerDataSource,
		NewServersDataSource,
		NewGatewayDataSource,
		NewGatewaysDataSource,
		NewToolDataSource,
		NewToolsDataSource,
		NewMCPResourceDataSource,
		NewMCPResourcesDataSource,
		NewPromptDataSource,
		NewPromptsDataSource,
		NewRootsDataSource,
		NewSSOProvidersDataSource,
		NewSSOProviderDataSource,
		NewTeamDataSource,
	}
}

func (p *ContextForgeProvider) Functions(ctx context.Context) []func() function.Function {
	return []func() function.Function{
		NewExampleFunction,
	}
}

func (p *ContextForgeProvider) Actions(ctx context.Context) []func() action.Action {
	return []func() action.Action{
		NewExampleAction,
	}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ContextForgeProvider{
			version: version,
		}
	}
}
