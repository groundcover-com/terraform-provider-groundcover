// Copyright groundcover 2024
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// monitorV2JsonResource is a codegen-friendly sibling of monitorV2Resource: identical schema
// and API behavior, except notification_settings.connected_app_params is a JSON string instead
// of a map-of-objects (schema.MapNestedAttribute). upjet — which generates the standalone
// Crossplane provider from this provider's schema (BE-2207) — cannot represent a nested map,
// so this variant exposes that one field as a JSON string (mirroring groundcover_connected_app
// vs groundcover_connected_app_json). The typed resource stays the default for HCL users.
//
// Everything else is delegated to the typed resource's logic via a typed bridge model, so the
// two resources never drift in behavior.
var (
	_ resource.Resource                   = &monitorV2JsonResource{}
	_ resource.ResourceWithConfigure      = &monitorV2JsonResource{}
	_ resource.ResourceWithImportState    = &monitorV2JsonResource{}
	_ resource.ResourceWithValidateConfig = &monitorV2JsonResource{}
)

func NewMonitorV2JsonResource() resource.Resource {
	return &monitorV2JsonResource{}
}

type monitorV2JsonResource struct {
	client ApiClient
}

// monitorV2JsonResourceModel mirrors monitorV2ResourceModel exactly except NotificationSettings,
// whose connected_app_params is a JSON string. Keep the non-notification fields in sync with
// monitorV2ResourceModel.
type monitorV2JsonResourceModel struct {
	ID                   types.String                            `tfsdk:"id"`
	Title                types.String                            `tfsdk:"title"`
	Severity             types.String                            `tfsdk:"severity"`
	MeasurementType      types.String                            `tfsdk:"measurement_type"`
	ExecutionErrorState  types.String                            `tfsdk:"execution_error_state"`
	NoDataState          types.String                            `tfsdk:"no_data_state"`
	IsPaused             types.Bool                              `tfsdk:"is_paused"`
	AutoResolve          types.Bool                              `tfsdk:"auto_resolve"`
	Category             types.String                            `tfsdk:"category"`
	Team                 types.String                            `tfsdk:"team"`
	Labels               types.Map                               `tfsdk:"labels"`
	Annotations          types.Map                               `tfsdk:"annotations"`
	Routing              types.List                              `tfsdk:"routing"`
	Query                *monitorV2QueryModel                    `tfsdk:"query"`
	Reducers             []monitorV2ReducerModel                 `tfsdk:"reducer"`
	Thresholds           []monitorV2ThresholdModel               `tfsdk:"threshold"`
	EvaluationInterval   *monitorV2EvaluationIntervalModel       `tfsdk:"evaluation_interval"`
	Display              *monitorV2DisplayModel                  `tfsdk:"display"`
	NotificationSettings *monitorV2JsonNotificationSettingsModel `tfsdk:"notification_settings"`
	IsProvisioned        types.Bool                              `tfsdk:"is_provisioned"`
}

type monitorV2JsonNotificationSettingsModel struct {
	Method                 types.String `tfsdk:"method"`
	ConnectedApps          types.List   `tfsdk:"connected_apps"`
	ConnectedAppParams     types.String `tfsdk:"connected_app_params"`
	StatusFilters          types.List   `tfsdk:"status_filters"`
	DisableRenotification  types.Bool   `tfsdk:"disable_renotification"`
	RenotificationInterval types.String `tfsdk:"renotification_interval"`
	HidePreviewGraph       types.Bool   `tfsdk:"hide_preview_graph"`
}

// connectedAppParamJSON is the JSON shape of a single connected_app_params entry.
// It mirrors the SDK's models.ConnectedAppDeliveryOptions (enforced by
// TestConnectedAppParamJSONTracksSDK); when the SDK gains a field, add it here and in
// the conversion helpers below.
type connectedAppParamJSON struct {
	Channels         []connectedAppChannelJSON `json:"channels"`
	TeamID           string                    `json:"team_id,omitempty"`
	AssigneeID       string                    `json:"assignee_id,omitempty"`
	DelegateID       string                    `json:"delegate_id,omitempty"`
	ProjectID        string                    `json:"project_id,omitempty"`
	ResolvedStatusID string                    `json:"resolved_status_id,omitempty"`
	LabelIDs         []string                  `json:"label_ids,omitempty"`
	AutoResolve      bool                      `json:"auto_resolve,omitempty"`
}

// connectedAppChannelJSON is the JSON shape of a single Slack channel entry.
type connectedAppChannelJSON struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

func (r *monitorV2JsonResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_monitor_v2_json"
}

func (r *monitorV2JsonResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	// Reuse the typed monitor_v2 schema verbatim, then swap the one un-codegenable attribute
	// (notification_settings.connected_app_params) from a nested map to a JSON string. This keeps
	// the two schemas in lockstep automatically.
	var base resource.SchemaResponse
	(&monitorV2Resource{}).Schema(ctx, req, &base)
	s := base.Schema

	ns := s.Blocks["notification_settings"].(schema.SingleNestedBlock)
	ns.Attributes["connected_app_params"] = schema.StringAttribute{
		MarkdownDescription: "JSON-encoded per-connected-app delivery options keyed by connected app ID. String form of `groundcover_monitor_v2.connected_app_params`, for schema code generators (Crossplane/upjet) that cannot represent nested maps. Each entry is an object with: `channels` (list of `{ id (required), name }`) and the optional Linear fields `team_id`, `assignee_id`, `delegate_id`, `project_id`, `resolved_status_id`, `label_ids` (list of strings), and `auto_resolve` (bool). Example: `jsonencode({ \"app-id\" = { channels = [{ id = \"C123\", name = \"#alerts\" }], team_id = \"T1\", label_ids = [\"L1\"], auto_resolve = true } })`.",
		Optional:            true,
	}
	s.Blocks["notification_settings"] = ns

	s.MarkdownDescription = "Manages a groundcover Monitor with a typed Terraform schema. Functionally identical to `groundcover_monitor_v2`, but `notification_settings.connected_app_params` is a JSON string, making it usable by schema code generators (Crossplane/upjet) that cannot represent nested maps."
	resp.Schema = s
}

func (r *monitorV2JsonResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(ApiClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type",
			fmt.Sprintf("Expected provider.ApiClient, got: %T. Please report this issue to the provider developers.", req.ProviderData))
		return
	}
	r.client = client
}

func (r *monitorV2JsonResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config monitorV2JsonResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	typed := config.toTyped(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	validateMonitorV2Config(ctx, typed, &resp.Diagnostics)
}

func (r *monitorV2JsonResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan monitorV2JsonResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	typed := plan.toTyped(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	createReq, diags := buildMonitorV2CreateRequest(ctx, typed)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := r.client.CreateMonitorV2(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create monitor, got error: %s", err.Error()))
		return
	}
	if apiResp == nil || apiResp.MonitorID == "" {
		resp.Diagnostics.AddError("API Error", "Monitor creation response did not contain a MonitorID")
		return
	}

	typed.ID = types.StringValue(apiResp.MonitorID)
	if err := r.readTyped(ctx, apiResp.MonitorID, typed, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read created monitor %s, got error: %s", apiResp.MonitorID, err))
		return
	}
	typed.IsProvisioned = types.BoolValue(true)

	result := monitorV2JsonModelFromTyped(ctx, typed, &resp.Diagnostics)
	// connected_app_params is Optional (not Computed): the authored JSON string must round-trip
	// unchanged, so preserve it rather than the re-serialized remote form.
	result.preserveAuthoredParams(plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, result)...)
}

func (r *monitorV2JsonResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state monitorV2JsonResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	typed := state.toTyped(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if err := r.readTyped(ctx, id, typed, &resp.Diagnostics); err != nil {
		if errors.Is(err, ErrNotFound) {
			tflog.Warn(ctx, fmt.Sprintf("Monitor %s not found, removing from state", id))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read monitor %s, got error: %s", id, err))
		return
	}

	var err error
	typed.IsProvisioned, err = refreshMonitorIsProvisioned(ctx, r.client, id, typed.IsProvisioned)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read monitor %s details, got error: %s", id, err))
		return
	}

	result := monitorV2JsonModelFromTyped(ctx, typed, &resp.Diagnostics)
	// Keep the authored JSON string when it is semantically equal to the remote params, so JSON
	// formatting differences don't surface as perpetual drift.
	result.preserveParamsIfUnchanged(state)
	resp.Diagnostics.Append(resp.State.Set(ctx, result)...)
}

func (r *monitorV2JsonResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan monitorV2JsonResourceModel
	var state monitorV2JsonResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	typed := plan.toTyped(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	updateReq, diags := buildMonitorV2UpdateRequest(ctx, typed)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	if err := r.client.UpdateMonitorV2(ctx, id, updateReq); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update monitor %s, got error: %s", id, err.Error()))
		return
	}

	typed.ID = types.StringValue(id)
	if err := r.readTyped(ctx, id, typed, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read updated monitor %s, got error: %s", id, err))
		return
	}
	typed.IsProvisioned = types.BoolValue(true)

	result := monitorV2JsonModelFromTyped(ctx, typed, &resp.Diagnostics)
	result.preserveAuthoredParams(plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, result)...)
}

func (r *monitorV2JsonResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state monitorV2JsonResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()
	if err := r.client.DeleteMonitorV2(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete monitor %s, got error: %s", id, err))
	}
}

func (r *monitorV2JsonResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// readTyped reuses the typed resource's SDK->model mapping (including duration preservation).
func (r *monitorV2JsonResource) readTyped(ctx context.Context, id string, typed *monitorV2ResourceModel, diags *diag.Diagnostics) error {
	tr := &monitorV2Resource{client: r.client}
	return tr.readMonitorV2IntoState(ctx, id, typed, diags)
}

// toTyped converts the JSON model into the typed model, parsing the connected_app_params JSON
// string into the nested map the shared logic expects.
func (m *monitorV2JsonResourceModel) toTyped(ctx context.Context, diags *diag.Diagnostics) *monitorV2ResourceModel {
	typed := &monitorV2ResourceModel{}
	copyMonitorV2SharedFields(m, typed)
	if m.NotificationSettings != nil {
		ns := m.NotificationSettings
		typed.NotificationSettings = &monitorV2NotificationSettingsModel{
			Method:                 ns.Method,
			ConnectedApps:          ns.ConnectedApps,
			ConnectedAppParams:     connectedAppParamsJSONToMap(ctx, ns.ConnectedAppParams, diags),
			StatusFilters:          ns.StatusFilters,
			DisableRenotification:  ns.DisableRenotification,
			RenotificationInterval: ns.RenotificationInterval,
			HidePreviewGraph:       ns.HidePreviewGraph,
		}
	}
	return typed
}

// monitorV2JsonModelFromTyped converts the typed model (post-read) back into the JSON model,
// serializing the nested params map into a JSON string.
func monitorV2JsonModelFromTyped(ctx context.Context, typed *monitorV2ResourceModel, diags *diag.Diagnostics) *monitorV2JsonResourceModel {
	m := &monitorV2JsonResourceModel{}
	copyMonitorV2SharedFields(typed, m)
	if typed.NotificationSettings != nil {
		ns := typed.NotificationSettings
		m.NotificationSettings = &monitorV2JsonNotificationSettingsModel{
			Method:                 ns.Method,
			ConnectedApps:          ns.ConnectedApps,
			ConnectedAppParams:     connectedAppParamsMapToJSON(ctx, ns.ConnectedAppParams, diags),
			StatusFilters:          ns.StatusFilters,
			DisableRenotification:  ns.DisableRenotification,
			RenotificationInterval: ns.RenotificationInterval,
			HidePreviewGraph:       ns.HidePreviewGraph,
		}
	}
	return m
}

// copyMonitorV2SharedFields copies every field shared by name+type between the typed and JSON
// monitor models. The two models are identical except NotificationSettings (skipped here and
// handled explicitly by callers). Doing this by reflection means a new field added to both models
// is carried across automatically and can't be silently dropped by a stale hand-written copy;
// TestMonitorV2JsonModelParity keeps the two struct definitions in lockstep so this stays total.
// NOTE: reflection field copy; if a non-shared field ever needs special handling, add it to
// the skip set alongside NotificationSettings.
func copyMonitorV2SharedFields(src, dst any) {
	sv := reflect.ValueOf(src).Elem()
	dv := reflect.ValueOf(dst).Elem()
	st := sv.Type()
	for i := 0; i < st.NumField(); i++ {
		name := st.Field(i).Name
		if name == "NotificationSettings" {
			continue
		}
		df := dv.FieldByName(name)
		if df.IsValid() && df.CanSet() && df.Type() == sv.Field(i).Type() {
			df.Set(sv.Field(i))
		}
	}
}

// preserveAuthoredParams keeps the params JSON string exactly as the user authored it (required
// for Optional attributes to round-trip on Create/Update).
func (m *monitorV2JsonResourceModel) preserveAuthoredParams(plan monitorV2JsonResourceModel) {
	if m.NotificationSettings != nil && plan.NotificationSettings != nil {
		m.NotificationSettings.ConnectedAppParams = plan.NotificationSettings.ConnectedAppParams
	}
}

// preserveParamsIfUnchanged keeps the prior state's params JSON string when it is semantically
// equal to the freshly-read remote value, avoiding diffs from JSON formatting alone.
func (m *monitorV2JsonResourceModel) preserveParamsIfUnchanged(prior monitorV2JsonResourceModel) {
	if m.NotificationSettings == nil || prior.NotificationSettings == nil {
		return
	}
	priorStr := prior.NotificationSettings.ConnectedAppParams
	fresh := m.NotificationSettings.ConnectedAppParams
	if priorStr.IsNull() || priorStr.IsUnknown() {
		return
	}
	// The SDK carries no params for an empty/absent map, so the remote always reads back as null.
	// Keep an authored-but-empty object (e.g. "{}") so it doesn't flip to null and churn the plan;
	// a non-empty authored value vs a null remote is real drift and is left to surface.
	if fresh.IsNull() || fresh.IsUnknown() {
		if connectedAppParamsEmpty(priorStr.ValueString()) {
			m.NotificationSettings.ConnectedAppParams = priorStr
		}
		return
	}
	if connectedAppParamsJSONEqual(priorStr.ValueString(), fresh.ValueString()) {
		m.NotificationSettings.ConnectedAppParams = priorStr
	}
}

func connectedAppParamsJSONEqual(a, b string) bool {
	var pa, pb map[string]connectedAppParamJSON
	if json.Unmarshal([]byte(a), &pa) != nil || json.Unmarshal([]byte(b), &pb) != nil {
		return false
	}
	return reflect.DeepEqual(pa, pb)
}

// connectedAppParamsEmpty reports whether s is a JSON object with no entries (e.g. "{}" or "null").
func connectedAppParamsEmpty(s string) bool {
	var p map[string]connectedAppParamJSON
	return json.Unmarshal([]byte(s), &p) == nil && len(p) == 0
}

// connectedAppParamsJSONToMap parses the JSON-string params into the nested types.Map that the
// shared monitor_v2 logic consumes. Null/unknown pass through unchanged.
func connectedAppParamsJSONToMap(ctx context.Context, value types.String, diags *diag.Diagnostics) types.Map {
	objectType := types.ObjectType{AttrTypes: monitorV2ConnectedAppDeliveryOptionsAttrTypes()}
	if value.IsNull() {
		return types.MapNull(objectType)
	}
	if value.IsUnknown() {
		return types.MapUnknown(objectType)
	}

	// Decode strictly so a typo in a nested key (e.g. "chanels") is rejected rather than
	// silently dropped — otherwise the request would lose channels while state still looks valid.
	dec := json.NewDecoder(strings.NewReader(value.ValueString()))
	dec.DisallowUnknownFields()
	var parsed map[string]connectedAppParamJSON
	if err := dec.Decode(&parsed); err != nil {
		diags.AddAttributeError(
			path.Root("notification_settings").AtName("connected_app_params"),
			"Invalid connected_app_params JSON",
			fmt.Sprintf("`connected_app_params` must be a JSON object keyed by connected app ID with only a `channels` list of {id,name} objects, e.g. {\"app-id\":{\"channels\":[{\"id\":\"C123\"}]}}: %v", err),
		)
		return types.MapNull(objectType)
	}
	if parsed == nil {
		// A scalar payload errors above; literal `null` decodes to a nil map without error. Reject
		// it rather than silently treating it as unset — omit the attribute for "no params".
		diags.AddAttributeError(
			path.Root("notification_settings").AtName("connected_app_params"),
			"Invalid connected_app_params JSON",
			"`connected_app_params` must be a JSON object (e.g. {\"app-id\":{\"channels\":[{\"id\":\"C123\"}]}}), not null. Omit the attribute to leave it unset.",
		)
		return types.MapNull(objectType)
	}
	if len(parsed) == 0 {
		// Explicit empty object `{}`: no per-app params. Kept distinct from null above.
		return types.MapNull(objectType)
	}

	sdkParams := make(models.ConnectedAppParams, len(parsed))
	for appID, p := range parsed {
		channels := make([]*models.ConnectedAppChannel, 0, len(p.Channels))
		for _, ch := range p.Channels {
			if ch.ID == "" {
				diags.AddAttributeError(
					path.Root("notification_settings").AtName("connected_app_params"),
					"Invalid connected_app_params JSON",
					fmt.Sprintf("each channel under app %q must have a non-empty `id`, e.g. {%q:{\"channels\":[{\"id\":\"C123\"}]}}", appID, appID),
				)
				continue
			}
			id := ch.ID
			channels = append(channels, &models.ConnectedAppChannel{ID: &id, Name: ch.Name})
		}
		sdkParams[appID] = models.ConnectedAppDeliveryOptions{
			Channels:         channels,
			TeamID:           p.TeamID,
			AssigneeID:       p.AssigneeID,
			DelegateID:       p.DelegateID,
			ProjectID:        p.ProjectID,
			ResolvedStatusID: p.ResolvedStatusID,
			LabelIDs:         p.LabelIDs,
			AutoResolve:      p.AutoResolve,
		}
	}
	return monitorV2ConnectedAppParamsType(ctx, sdkParams, diags)
}

// connectedAppParamsMapToJSON serializes the nested params types.Map into a JSON string.
func connectedAppParamsMapToJSON(ctx context.Context, value types.Map, diags *diag.Diagnostics) types.String {
	if value.IsNull() || value.IsUnknown() {
		return types.StringNull()
	}

	var elements map[string]monitorV2ConnectedAppDeliveryOptionsModel
	diags.Append(value.ElementsAs(ctx, &elements, false)...)
	if len(elements) == 0 {
		return types.StringNull()
	}

	out := make(map[string]connectedAppParamJSON, len(elements))
	for appID, opts := range elements {
		sdkChannels := monitorV2ChannelsToSDK(ctx, opts.Channels, diags)
		channels := make([]connectedAppChannelJSON, 0, len(sdkChannels))
		for _, ch := range sdkChannels {
			id := ""
			if ch.ID != nil {
				id = *ch.ID
			}
			channels = append(channels, connectedAppChannelJSON{ID: id, Name: ch.Name})
		}
		out[appID] = connectedAppParamJSON{
			Channels:         channels,
			TeamID:           opts.TeamID.ValueString(),
			AssigneeID:       opts.AssigneeID.ValueString(),
			DelegateID:       opts.DelegateID.ValueString(),
			ProjectID:        opts.ProjectID.ValueString(),
			ResolvedStatusID: opts.ResolvedStatusID.ValueString(),
			LabelIDs:         monitorV2StringList(ctx, opts.LabelIDs, diags),
			AutoResolve:      opts.AutoResolve.ValueBool(),
		}
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		diags.AddError("Error encoding connected_app_params", err.Error())
		return types.StringNull()
	}
	return types.StringValue(string(encoded))
}
