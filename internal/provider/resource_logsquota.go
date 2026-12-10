// Copyright groundcover 2026
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &logsQuotaResource{}
var _ resource.ResourceWithConfigure = &logsQuotaResource{}
var _ resource.ResourceWithImportState = &logsQuotaResource{}
var _ resource.ResourceWithValidateConfig = &logsQuotaResource{}

const (
	logsQuotaMethodNone          = "noNotifications"
	logsQuotaMethodRoutes        = "notificationRoutes"
	logsQuotaMethodConnectedApps = "connectedApps"

	logsQuotaDefaultWarningPercent = 70

	logsQuotaSettingsNotReferencedSummary = "Logs Quota Settings Not Referenced"
)

var logsQuotaGroupByFields = []string{"env", "cluster", "namespace", "workload", "level", "source"}

func NewLogsQuotaResource() resource.Resource {
	return &logsQuotaResource{}
}

type logsQuotaResource struct{ client ApiClient }

type logsQuotaResourceModel struct {
	ID            types.String                 `tfsdk:"id"`
	Name          types.String                 `tfsdk:"name"`
	Description   types.String                 `tfsdk:"description"`
	Enabled       types.Bool                   `tfsdk:"enabled"`
	Query         types.String                 `tfsdk:"query"`
	Unit          types.String                 `tfsdk:"unit"`
	Limit         types.Int64                  `tfsdk:"limit"`
	GroupBy       types.Set                    `tfsdk:"group_by"`
	SettingsID    types.String                 `tfsdk:"settings_id"`
	Notifications *logsQuotaNotificationsModel `tfsdk:"notifications"`
	IsProvisioned types.Bool                   `tfsdk:"is_provisioned"`
	CreatedBy     types.String                 `tfsdk:"created_by"`
	CreatedAt     types.String                 `tfsdk:"created_at"`
	UpdatedBy     types.String                 `tfsdk:"updated_by"`
	UpdatedAt     types.String                 `tfsdk:"updated_at"`
}

type logsQuotaNotificationsModel struct {
	Method             types.String `tfsdk:"method"`
	ConnectedApps      types.List   `tfsdk:"connected_apps"`
	ConnectedAppParams types.Map    `tfsdk:"connected_app_params"`
	WarningEnabled     types.Bool   `tfsdk:"warning_enabled"`
	WarningPercent     types.Int64  `tfsdk:"warning_percent"`
	BlockEnabled       types.Bool   `tfsdk:"block_enabled"`
}

func (r *logsQuotaResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_logs_quota"
}

func (r *logsQuotaResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a groundcover logs quota: a cap on how many logs (or bytes of logs) matching a query are ingested per UTC hour or day. " +
			"Once a group reaches the limit, its logs are dropped until the hour or day ends. " +
			"The interval is shared by every logs quota and is managed by `groundcover_logs_quota_settings`. " +
			"Removing the resource deletes the quota and its monitors. Import with the quota ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Quota ID.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Quota name, unique among the logs quotas.",
				Required:            true,
				Validators:          []validator.String{nonWhitespaceStringValidator{}},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Quota description.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the quota counts and blocks. Defaults to `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"query": schema.StringAttribute{
				MarkdownDescription: "gcQL query selecting the logs the quota counts: exact matches, `in()` and text contains, on `env`, `cluster`, `namespace`, `workload`, `level` and `source`. Validated by the API on apply.",
				Required:            true,
			},
			"unit": schema.StringAttribute{
				MarkdownDescription: "What the limit counts: `count` (logs) or `bytes`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf("count", "bytes")},
			},
			"limit": schema.Int64Attribute{
				MarkdownDescription: "Limit per interval, in the unit.",
				Required:            true,
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
			"group_by": schema.SetAttribute{
				MarkdownDescription: "Fields whose value combinations each get their own count and limit: any of `env`, `cluster`, `namespace`, `workload`, `level` and `source`. Empty counts every matching log together.",
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				Default:             setdefault.StaticValue(types.SetValueMust(types.StringType, nil)),
				Validators:          []validator.Set{setvalidator.ValueStringsAre(stringvalidator.OneOf(logsQuotaGroupByFields...))},
			},
			"settings_id": schema.StringAttribute{
				MarkdownDescription: "ID of the `groundcover_logs_quota_settings` resource whose interval the limit is per (always `logs`). " +
					"Reference it so the interval is managed in Terraform and set before the quota is created. Not sent to the API.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.OneOf(logsQuotaSettingsID)},
			},
			"is_provisioned": schema.BoolAttribute{
				MarkdownDescription: "Whether groundcover marks the quota as managed by Terraform. Set by the provider on every create and update.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{planIsProvisionedTrue{}},
			},
			"created_by": schema.StringAttribute{
				MarkdownDescription: "Who created the quota.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "When the quota was created.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_by": schema.StringAttribute{MarkdownDescription: "Who last changed the quota.", Computed: true},
			"updated_at": schema.StringAttribute{MarkdownDescription: "When the quota last changed.", Computed: true},
		},
		Blocks: map[string]schema.Block{
			"notifications": schema.SingleNestedBlock{
				MarkdownDescription: "Warning and block notifications. Each raises an issue per group on the Issues page, and `method` decides where else it goes. " +
					"Omitted, the quota warns at 70% and notifies on block, raising issues only.",
				Attributes: map[string]schema.Attribute{
					"method": schema.StringAttribute{
						MarkdownDescription: "How the notifications are delivered: `noNotifications` (issues only; the default), `notificationRoutes` (through the notification routes they match) or `connectedApps` (to `connected_apps`).",
						Optional:            true,
						Computed:            true,
						Default:             stringdefault.StaticString(logsQuotaMethodNone),
						Validators:          []validator.String{stringvalidator.OneOf(logsQuotaMethodNone, logsQuotaMethodRoutes, logsQuotaMethodConnectedApps)},
					},
					"connected_apps": schema.ListAttribute{
						MarkdownDescription: "Connected app IDs to notify. Required, and only allowed, when `method` is `connectedApps`.",
						Optional:            true,
						ElementType:         types.StringType,
					},
					"connected_app_params": connectedAppParamsAttribute(),
					"warning_enabled": schema.BoolAttribute{
						MarkdownDescription: "Whether a group gets a warning when it reaches `warning_percent` of the limit. Defaults to `true`.",
						Optional:            true,
						Computed:            true,
						Default:             booldefault.StaticBool(true),
					},
					"warning_percent": schema.Int64Attribute{
						MarkdownDescription: "Percent of the limit, from 1 to 99, at which a group gets its warning. Defaults to `70`.",
						Optional:            true,
						Computed:            true,
						Default:             int64default.StaticInt64(logsQuotaDefaultWarningPercent),
						Validators:          []validator.Int64{int64validator.Between(1, 99)},
					},
					"block_enabled": schema.BoolAttribute{
						MarkdownDescription: "Whether a group's block, when it reaches the limit and its logs are dropped, is notified. Defaults to `true`.",
						Optional:            true,
						Computed:            true,
						Default:             booldefault.StaticBool(true),
					},
				},
			},
		},
	}
}

func (r *logsQuotaResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *logsQuotaResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config logsQuotaResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.SettingsID.IsNull() {
		resp.Diagnostics.AddAttributeWarning(
			path.Root("settings_id"),
			logsQuotaSettingsNotReferencedSummary,
			"The quota's limit is per the interval in the logs quota settings, which this configuration doesn't manage. "+
				"Add a groundcover_logs_quota_settings resource and set settings_id = groundcover_logs_quota_settings.<name>.id, "+
				"so the interval is declared in Terraform and set before the quota is created.",
		)
	}
	logsQuotaValidateNotifications(ctx, config.Notifications, &resp.Diagnostics)
}

func logsQuotaValidateNotifications(ctx context.Context, n *logsQuotaNotificationsModel, diags *diag.Diagnostics) {
	if n == nil || n.Method.IsUnknown() {
		return
	}
	isConnectedApps := n.Method.ValueString() == logsQuotaMethodConnectedApps
	appsKnown := !n.ConnectedApps.IsNull() && !n.ConnectedApps.IsUnknown()
	paramsKnown := !n.ConnectedAppParams.IsNull() && !n.ConnectedAppParams.IsUnknown()

	if !isConnectedApps {
		if appsKnown {
			diags.AddAttributeError(path.Root("notifications").AtName("connected_apps"), "Invalid notifications combination",
				"`notifications.connected_apps` can only be set when notifications.method is `connectedApps`.")
		}
		if paramsKnown {
			diags.AddAttributeError(path.Root("notifications").AtName("connected_app_params"), "Invalid notifications combination",
				"`notifications.connected_app_params` can only be set when notifications.method is `connectedApps`.")
		}
		return
	}
	if n.ConnectedApps.IsUnknown() {
		return
	}
	if !appsKnown || len(n.ConnectedApps.Elements()) == 0 {
		diags.AddAttributeError(path.Root("notifications").AtName("connected_apps"), "Missing connected apps",
			"`notifications.connected_apps` must be set and non-empty when notifications.method is `connectedApps`.")
		return
	}
	if !paramsKnown {
		return
	}
	var apps []types.String
	diags.Append(n.ConnectedApps.ElementsAs(ctx, &apps, false)...)
	for appID := range n.ConnectedAppParams.Elements() {
		if !slices.ContainsFunc(apps, func(app types.String) bool { return app.IsUnknown() || app.ValueString() == appID }) {
			diags.AddAttributeError(path.Root("notifications").AtName("connected_app_params").AtMapKey(appID), "Unknown connected app",
				fmt.Sprintf("`notifications.connected_app_params` names %q, which isn't in notifications.connected_apps.", appID))
		}
	}
}

func (r *logsQuotaResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan logsQuotaResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := logsQuotaRequestFromModel(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateLogsQuota(ctx, body)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Logs Quota", fmt.Sprintf("Failed to create logs quota %q: %s", plan.Name.ValueString(), err))
		return
	}
	model := logsQuotaModelFromAPI(ctx, created, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *logsQuotaResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state logsQuotaResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.ID.ValueString() == "" {
		resp.State.RemoveResource(ctx)
		return
	}
	got, err := r.client.GetLogsQuota(ctx, state.ID.ValueString())
	if errors.Is(err, ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Logs Quota", fmt.Sprintf("Failed to read logs quota %q: %s", state.ID.ValueString(), err))
		return
	}
	model := logsQuotaModelFromAPI(ctx, got, state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *logsQuotaResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state logsQuotaResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := logsQuotaRequestFromModel(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.UpdateLogsQuota(ctx, state.ID.ValueString(), body)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Logs Quota", fmt.Sprintf("Failed to update logs quota %q: %s", state.ID.ValueString(), err))
		return
	}
	model := logsQuotaModelFromAPI(ctx, updated, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *logsQuotaResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state logsQuotaResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteLogsQuota(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to Delete Logs Quota", fmt.Sprintf("Failed to delete logs quota %q: %s", state.ID.ValueString(), err))
	}
}

func (r *logsQuotaResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func logsQuotaRequestFromModel(ctx context.Context, model logsQuotaResourceModel, diags *diag.Diagnostics) *models.IngestionQuotaRequest {
	name, query, unit, limit := model.Name.ValueString(), model.Query.ValueString(), model.Unit.ValueString(), model.Limit.ValueInt64()
	enabled, isProvisioned := model.Enabled.ValueBool(), true
	groupBy := []string{}
	if !model.GroupBy.IsNull() && !model.GroupBy.IsUnknown() {
		diags.Append(model.GroupBy.ElementsAs(ctx, &groupBy, false)...)
		slices.Sort(groupBy)
	}
	return &models.IngestionQuotaRequest{
		Name:          &name,
		Description:   model.Description.ValueString(),
		Enabled:       &enabled,
		Query:         &query,
		Unit:          &unit,
		Limit:         &limit,
		GroupBy:       groupBy,
		Notifications: logsQuotaNotificationsToSDK(ctx, model.Notifications, diags),
		IsProvisioned: &isProvisioned,
	}
}

func logsQuotaNotificationsToSDK(ctx context.Context, n *logsQuotaNotificationsModel, diags *diag.Diagnostics) *models.IngestionQuotaNotificationsRequest {
	if n == nil {
		n = &logsQuotaNotificationsModel{}
	}
	warningEnabled := boolOr(n.WarningEnabled, true)
	warningPercent := int64Or(n.WarningPercent, logsQuotaDefaultWarningPercent)
	blockEnabled := boolOr(n.BlockEnabled, true)
	method := logsQuotaMethodNone
	if !n.Method.IsNull() && !n.Method.IsUnknown() {
		method = n.Method.ValueString()
	}
	connectedApps := monitorV2StringList(ctx, n.ConnectedApps, diags)
	if connectedApps == nil {
		connectedApps = []string{}
	}
	return &models.IngestionQuotaNotificationsRequest{
		WarningEnabled:     &warningEnabled,
		WarningPercent:     &warningPercent,
		BlockEnabled:       &blockEnabled,
		Method:             method,
		ConnectedApps:      connectedApps,
		ConnectedAppParams: monitorV2ConnectedAppParamsToSDK(ctx, n.ConnectedAppParams, diags),
	}
}

func logsQuotaModelFromAPI(ctx context.Context, q *models.IngestionQuota, prior logsQuotaResourceModel, diags *diag.Diagnostics) logsQuotaResourceModel {
	groupBy, setDiags := types.SetValueFrom(ctx, types.StringType, nonNilStrings(q.GroupBy))
	diags.Append(setDiags...)
	return logsQuotaResourceModel{
		ID:            types.StringValue(q.ID),
		Name:          types.StringValue(q.Name),
		Description:   types.StringValue(q.Description),
		Enabled:       types.BoolValue(q.Enabled),
		Query:         types.StringValue(q.Query),
		Unit:          types.StringValue(q.Unit),
		Limit:         types.Int64Value(q.Limit),
		GroupBy:       groupBy,
		SettingsID:    prior.SettingsID,
		Notifications: logsQuotaNotificationsFromSDK(ctx, q.Notifications, prior.Notifications, diags),
		IsProvisioned: types.BoolValue(q.IsProvisioned),
		CreatedBy:     types.StringValue(q.CreatedBy),
		CreatedAt:     types.StringValue(q.CreatedAt.String()),
		UpdatedBy:     types.StringValue(q.UpdatedBy),
		UpdatedAt:     types.StringValue(q.UpdatedAt.String()),
	}
}

func logsQuotaNotificationsFromSDK(ctx context.Context, n *models.IngestionQuotaNotifications, prior *logsQuotaNotificationsModel, diags *diag.Diagnostics) *logsQuotaNotificationsModel {
	if n == nil || (prior == nil && logsQuotaNotificationsAreDefault(n)) {
		return nil
	}
	method := n.Method
	if method == "" {
		method = logsQuotaMethodNone
	}
	connectedApps := monitorV2StringListType(ctx, n.ConnectedApps, diags)
	connectedAppParams := monitorV2ConnectedAppParamsType(ctx, n.ConnectedAppParams, diags)
	if prior != nil {
		if logsQuotaKnownNonNull(prior.ConnectedApps) &&
			monitorV2StringListType(ctx, monitorV2StringList(ctx, prior.ConnectedApps, diags), diags).Equal(connectedApps) {
			connectedApps = prior.ConnectedApps
		}
		if logsQuotaKnownNonNull(prior.ConnectedAppParams) &&
			monitorV2ConnectedAppParamsType(ctx, monitorV2ConnectedAppParamsToSDK(ctx, prior.ConnectedAppParams, diags), diags).Equal(connectedAppParams) {
			connectedAppParams = prior.ConnectedAppParams
		}
	}
	return &logsQuotaNotificationsModel{
		Method:             types.StringValue(method),
		ConnectedApps:      connectedApps,
		ConnectedAppParams: connectedAppParams,
		WarningEnabled:     types.BoolValue(n.WarningEnabled),
		WarningPercent:     types.Int64Value(n.WarningPercent),
		BlockEnabled:       types.BoolValue(n.BlockEnabled),
	}
}

func logsQuotaKnownNonNull(v attr.Value) bool {
	return !v.IsNull() && !v.IsUnknown()
}

func logsQuotaNotificationsAreDefault(n *models.IngestionQuotaNotifications) bool {
	return n.WarningEnabled && n.WarningPercent == logsQuotaDefaultWarningPercent && n.BlockEnabled &&
		(n.Method == "" || n.Method == logsQuotaMethodNone) && len(n.ConnectedApps) == 0 && len(n.ConnectedAppParams) == 0
}

func boolOr(v types.Bool, fallback bool) bool {
	if v.IsNull() || v.IsUnknown() {
		return fallback
	}
	return v.ValueBool()
}

func int64Or(v types.Int64, fallback int64) int64 {
	if v.IsNull() || v.IsUnknown() {
		return fallback
	}
	return v.ValueInt64()
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
