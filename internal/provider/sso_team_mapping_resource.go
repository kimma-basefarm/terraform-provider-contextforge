// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/kimma-basefarm/terraform-provider-contextforge/internal/client"
)

var _ resource.Resource = &SSOTeamMappingResource{}
var _ resource.ResourceWithConfigure = &SSOTeamMappingResource{}
var _ resource.ResourceWithImportState = &SSOTeamMappingResource{}

var teamMappingLocks sync.Map // map[providerID]*sync.Mutex

func teamMappingLock(providerID string) *sync.Mutex {
	actual, _ := teamMappingLocks.LoadOrStore(providerID, &sync.Mutex{})
	return actual.(*sync.Mutex)
}

func NewSSOTeamMappingResource() resource.Resource {
	return &SSOTeamMappingResource{}
}

type SSOTeamMappingResource struct {
	client *client.Client
}

type SSOTeamMappingResourceModel struct {
	ID         types.String `tfsdk:"id"`
	ProviderID types.String `tfsdk:"provider_id"`
	Group      types.String `tfsdk:"group"`
	TeamID     types.String `tfsdk:"team_id"`
	Role       types.String `tfsdk:"role"`
}

func (r *SSOTeamMappingResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sso_team_mapping"
}

func (r *SSOTeamMappingResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Maps one identity-provider group (from the token's `groups` claim) to a ContextForge team and role. Each resource performs a serialized read-modify-write of the provider's `team_mapping` object.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Resource identifier (`provider_id/url-escaped-group`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"provider_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "SSO provider ID (for example `coreidp`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"group": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "IdP group name from the token's `groups` claim. ContextForge matches group names case-insensitively.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"team_id": schema.StringAttribute{Required: true, MarkdownDescription: "Gateway team UUID."},
			"role": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("member"),
				MarkdownDescription: "Team role (`owner` or `member`). Defaults to `member`.",
				Validators:          []validator.String{stringvalidator.OneOf("owner", "member")},
			},
		},
	}
}

func (r *SSOTeamMappingResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *SSOTeamMappingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan SSOTeamMappingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.writeMapping(ctx, plan.ProviderID.ValueString(), plan.Group.ValueString(), plan.TeamID.ValueString(), plan.Role.ValueString()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create SSO team mapping: %s", err))
		return
	}
	r.setID(&plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SSOTeamMappingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state SSOTeamMappingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	provider, err := r.client.GetSSOProvider(ctx, state.ProviderID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read SSO provider: %s", err))
		return
	}
	if provider == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	raw, ok := provider.TeamMapping[state.Group.ValueString()]
	if !ok {
		resp.State.RemoveResource(ctx)
		return
	}
	teamID, role := decodeTeamMapping(raw)
	if teamID == "" {
		resp.State.RemoveResource(ctx)
		return
	}
	state.TeamID = types.StringValue(teamID)
	state.Role = types.StringValue(role)
	state.ID = types.StringValue(mappingID(state.ProviderID.ValueString(), state.Group.ValueString()))
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *SSOTeamMappingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan SSOTeamMappingResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.writeMapping(ctx, plan.ProviderID.ValueString(), plan.Group.ValueString(), plan.TeamID.ValueString(), plan.Role.ValueString()); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update SSO team mapping: %s", err))
		return
	}
	r.setID(&plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SSOTeamMappingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state SSOTeamMappingResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	providerID := state.ProviderID.ValueString()
	lock := teamMappingLock(providerID)
	lock.Lock()
	defer lock.Unlock()

	provider, err := r.client.GetSSOProvider(ctx, providerID)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read SSO provider: %s", err))
		return
	}
	if provider == nil {
		return
	}

	mapping := provider.TeamMapping
	if _, ok := mapping[state.Group.ValueString()]; !ok {
		return
	}
	delete(mapping, state.Group.ValueString())
	if err := r.writeRawMapping(ctx, providerID, mapping); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete SSO team mapping: %s", err))
	}
}

func (r *SSOTeamMappingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError("Invalid Import ID", "Expected `provider_id/group`, for example `coreidp/platform-engineers`.")
		return
	}
	group, err := url.PathUnescape(parts[1])
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Unable to unescape group: %s", err))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("provider_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("group"), group)...)
}

func (r *SSOTeamMappingResource) writeMapping(ctx context.Context, providerID, group, teamID, role string) error {
	lock := teamMappingLock(providerID)
	lock.Lock()
	defer lock.Unlock()

	provider, err := r.client.GetSSOProvider(ctx, providerID)
	if err != nil {
		return err
	}
	if provider == nil {
		return fmt.Errorf("SSO provider %q not found", providerID)
	}

	mapping := provider.TeamMapping
	if mapping == nil {
		mapping = map[string]json.RawMessage{}
	}
	encoded, err := encodeTeamMappingValue(mapping[group], teamID, role)
	if err != nil {
		return err
	}
	mapping[group] = encoded
	return r.writeRawMapping(ctx, providerID, mapping)
}

func (r *SSOTeamMappingResource) writeRawMapping(ctx context.Context, providerID string, mapping map[string]json.RawMessage) error {
	return r.client.UpdateSSOProvider(ctx, providerID, map[string]interface{}{
		"team_mapping": mapping,
	})
}

func (r *SSOTeamMappingResource) setID(data *SSOTeamMappingResourceModel) {
	data.ID = types.StringValue(mappingID(data.ProviderID.ValueString(), data.Group.ValueString()))
}

func mappingID(providerID, group string) string {
	return providerID + "/" + url.PathEscape(group)
}

func encodeTeamMappingValue(existing json.RawMessage, teamID, role string) (json.RawMessage, error) {
	// Preserve any extra keys (for example a future `conditions` field) on the
	// mapping being updated by editing the object rather than replacing it.
	var fields map[string]json.RawMessage
	if len(existing) > 0 {
		_ = json.Unmarshal(existing, &fields)
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}

	teamBytes, err := json.Marshal(teamID)
	if err != nil {
		return nil, err
	}
	roleBytes, err := json.Marshal(role)
	if err != nil {
		return nil, err
	}
	fields["team_id"] = teamBytes
	fields["role"] = roleBytes
	delete(fields, "id")
	return json.Marshal(fields)
}
