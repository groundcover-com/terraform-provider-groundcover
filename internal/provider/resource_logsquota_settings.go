// Copyright groundcover 2026
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-openapi/strfmt"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &logsQuotaSettingsResource{}
var _ resource.ResourceWithConfigure = &logsQuotaSettingsResource{}
var _ resource.ResourceWithImportState = &logsQuotaSettingsResource{}
var _ resource.ResourceWithModifyPlan = &logsQuotaSettingsResource{}

const (
	logsQuotaSettingsID = "logs"

	logsQuotaSettingsDeleteWarningSummary = "Logs Quota Settings Not Deleted"
	logsQuotaSettingsDeleteWarningDetail  = "The logs quota settings always exist in groundcover and cannot be deleted. " +
		"Destroying this resource only removes it from Terraform state; every logs quota keeps counting per the current interval."
	logsQuotaSettingsChangeWarningSummary = "Logs Quota Interval Changed"
)

func NewLogsQuotaSettingsResource() resource.Resource {
	return &logsQuotaSettingsResource{}
}

type logsQuotaSettingsResource struct{ client ApiClient }

type logsQuotaSettingsResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Interval      types.String `tfsdk:"interval"`
	IsProvisioned types.Bool   `tfsdk:"is_provisioned"`
	UpdatedBy     types.String `tfsdk:"updated_by"`
	UpdatedAt     types.String `tfsdk:"updated_at"`
}

func (r *logsQuotaSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_logs_quota_settings"
}

func (r *logsQuotaSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the settings every groundcover logs quota shares. The settings always exist: creating this resource adopts them, " +
			"and destroying it only removes it from Terraform state, leaving the interval as it is. Import with the ID `logs`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Signal the settings are for. Always `logs`. Reference it from `groundcover_logs_quota.settings_id`.",
				Computed:            true,
				Default:             stringdefault.StaticString(logsQuotaSettingsID),
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"interval": schema.StringAttribute{
				MarkdownDescription: "Interval every logs quota limit is per: `hour` or `day`. Counts start at the top of each UTC hour or day, and a block lasts until the next one. " +
					"Changing it rewrites every logs quota's monitors.",
				Required:   true,
				Validators: []validator.String{stringvalidator.OneOf("hour", "day")},
			},
			"is_provisioned": schema.BoolAttribute{
				MarkdownDescription: "Whether groundcover marks the settings as managed by Terraform. Set by the provider on every apply.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{planIsProvisionedTrue{}},
			},
			"updated_by": schema.StringAttribute{MarkdownDescription: "Who last changed the settings.", Computed: true},
			"updated_at": schema.StringAttribute{MarkdownDescription: "When the settings last changed.", Computed: true},
		},
	}
}

func (r *logsQuotaSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(ApiClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected provider.ApiClient, got %T", req.ProviderData))
		return
	}
	r.client = client
}

func (r *logsQuotaSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan logsQuotaSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.put(ctx, plan, &resp.State, &resp.Diagnostics)
}

func (r *logsQuotaSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	settings, err := r.client.GetLogsQuotaSettings(ctx)
	if errors.Is(err, ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Logs Quota Settings", fmt.Sprintf("Failed to read the logs quota settings: %s", err))
		return
	}
	model := logsQuotaSettingsModelFromAPI(settings.Interval, settings.IsProvisioned, settings.UpdatedBy, settings.UpdatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *logsQuotaSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan logsQuotaSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.put(ctx, plan, &resp.State, &resp.Diagnostics)
}

func (r *logsQuotaSettingsResource) put(ctx context.Context, plan logsQuotaSettingsResourceModel, state *tfsdk.State, diags *diag.Diagnostics) {
	updated, err := r.client.UpdateLogsQuotaSettings(ctx, logsQuotaSettingsRequestFromModel(plan))
	if err != nil {
		diags.AddError("Unable to Update Logs Quota Settings", fmt.Sprintf("Failed to update the logs quota settings: %s", err))
		return
	}
	if updated.Warning != "" {
		diags.AddWarning(logsQuotaSettingsChangeWarningSummary, updated.Warning)
	}
	model := logsQuotaSettingsModelFromAPI(updated.Interval, updated.IsProvisioned, updated.UpdatedBy, updated.UpdatedAt)
	diags.Append(state.Set(ctx, model)...)
}

func (r *logsQuotaSettingsResource) ModifyPlan(_ context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		resp.Diagnostics.AddWarning(logsQuotaSettingsDeleteWarningSummary, logsQuotaSettingsDeleteWarningDetail)
	}
}

func (r *logsQuotaSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning(logsQuotaSettingsDeleteWarningSummary, logsQuotaSettingsDeleteWarningDetail)
}

func (r *logsQuotaSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != logsQuotaSettingsID {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Import the logs quota settings with the ID %q, got %q.", logsQuotaSettingsID, req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func logsQuotaSettingsRequestFromModel(model logsQuotaSettingsResourceModel) *models.IngestionQuotaSettingsRequest {
	interval := model.Interval.ValueString()
	isProvisioned := true
	return &models.IngestionQuotaSettingsRequest{Interval: &interval, IsProvisioned: &isProvisioned}
}

func logsQuotaSettingsModelFromAPI(interval string, isProvisioned bool, updatedBy string, updatedAt strfmt.DateTime) logsQuotaSettingsResourceModel {
	return logsQuotaSettingsResourceModel{
		ID:            types.StringValue(logsQuotaSettingsID),
		Interval:      types.StringValue(interval),
		IsProvisioned: types.BoolValue(isProvisioned),
		UpdatedBy:     types.StringValue(updatedBy),
		UpdatedAt:     types.StringValue(updatedAt.String()),
	}
}
