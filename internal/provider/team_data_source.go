// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kimma-basefarm/terraform-provider-contextforge/internal/client"
)

var _ datasource.DataSource = &TeamDataSource{}

func NewTeamDataSource() datasource.DataSource {
	return &TeamDataSource{}
}

type TeamDataSource struct {
	client *client.Client
}

type TeamDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Slug        types.String `tfsdk:"slug"`
	Description types.String `tfsdk:"description"`
	CreatedBy   types.String `tfsdk:"created_by"`
	IsPersonal  types.Bool   `tfsdk:"is_personal"`
	Visibility  types.String `tfsdk:"visibility"`
	MaxMembers  types.Int64  `tfsdk:"max_members"`
	MemberCount types.Int64  `tfsdk:"member_count"`
	CreatedAt   types.String `tfsdk:"created_at"`
	UpdatedAt   types.String `tfsdk:"updated_at"`
	IsActive    types.Bool   `tfsdk:"is_active"`
}

func (d *TeamDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team"
}

func (d *TeamDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a ContextForge team by ID, name, or slug. This is useful for resolving team IDs for `contextforge_sso_team_mapping`.",
		Attributes: map[string]schema.Attribute{
			"id":           schema.StringAttribute{Optional: true, Computed: true, MarkdownDescription: "Team ID. Exactly one of `id`, `name`, or `slug` must be set."},
			"name":         schema.StringAttribute{Optional: true, MarkdownDescription: "Exact team name (case-insensitive)."},
			"slug":         schema.StringAttribute{Optional: true, MarkdownDescription: "Exact team slug."},
			"description":  schema.StringAttribute{Computed: true, MarkdownDescription: "Team description."},
			"created_by":   schema.StringAttribute{Computed: true, MarkdownDescription: "Email address of the team creator."},
			"is_personal":  schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether this is a personal team."},
			"visibility":   schema.StringAttribute{Computed: true, MarkdownDescription: "Team visibility."},
			"max_members":  schema.Int64Attribute{Computed: true, MarkdownDescription: "Per-team member limit override."},
			"member_count": schema.Int64Attribute{Computed: true, MarkdownDescription: "Current member count."},
			"created_at":   schema.StringAttribute{Computed: true, MarkdownDescription: "Creation timestamp."},
			"updated_at":   schema.StringAttribute{Computed: true, MarkdownDescription: "Last update timestamp."},
			"is_active":    schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the team is active."},
		},
	}
}

func (d *TeamDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *TeamDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data TeamDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	set := 0
	if !data.ID.IsNull() && !data.ID.IsUnknown() && data.ID.ValueString() != "" {
		set++
	}
	if !data.Name.IsNull() && !data.Name.IsUnknown() && data.Name.ValueString() != "" {
		set++
	}
	if !data.Slug.IsNull() && !data.Slug.IsUnknown() && data.Slug.ValueString() != "" {
		set++
	}
	if set != 1 {
		resp.Diagnostics.AddError("Invalid Team Lookup", "Exactly one of `id`, `name`, or `slug` must be set.")
		return
	}

	var team *client.Team
	var err error
	switch {
	case !data.ID.IsNull() && !data.ID.IsUnknown() && data.ID.ValueString() != "":
		team, err = d.client.GetTeam(ctx, data.ID.ValueString())
	case !data.Name.IsNull() && !data.Name.IsUnknown() && data.Name.ValueString() != "":
		team, err = d.client.FindTeam(ctx, data.Name.ValueString())
	default:
		team, err = d.client.FindTeam(ctx, data.Slug.ValueString())
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to look up team: %s", err))
		return
	}
	if team == nil {
		resp.Diagnostics.AddError("Team Not Found", "No team matched the requested id/name/slug.")
		return
	}

	data.ID = types.StringValue(team.ID)
	data.Name = types.StringValue(team.Name)
	data.Slug = types.StringValue(team.Slug)
	data.Description = types.StringPointerValue(team.Description)
	data.CreatedBy = types.StringValue(team.CreatedBy)
	data.IsPersonal = types.BoolValue(team.IsPersonal)
	data.Visibility = types.StringPointerValue(team.Visibility)
	if team.MaxMembers != nil {
		maxMembers := int64(*team.MaxMembers)
		data.MaxMembers = types.Int64PointerValue(&maxMembers)
	} else {
		data.MaxMembers = types.Int64Null()
	}
	data.MemberCount = types.Int64Value(int64(team.MemberCount))
	data.CreatedAt = types.StringValue(team.CreatedAt)
	data.UpdatedAt = types.StringValue(team.UpdatedAt)
	data.IsActive = types.BoolValue(team.IsActive)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
