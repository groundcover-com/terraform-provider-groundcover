package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"gopkg.in/yaml.v3"
)

var _ resource.Resource = &monitorResource{}
var _ resource.ResourceWithImportState = &monitorResource{}
var _ resource.ResourceWithConfigure = &monitorResource{}
var _ resource.ResourceWithModifyPlan = &monitorResource{}

func NewMonitorResource() resource.Resource {
	return &monitorResource{}
}

type monitorResource struct {
	client ApiClient
}

type monitorResourceModel struct {
	Id            types.String `tfsdk:"id"`
	MonitorYaml   types.String `tfsdk:"monitor_yaml"`
	IsProvisioned types.Bool   `tfsdk:"is_provisioned"`
}

func (r *monitorResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_monitor"
}

func (r *monitorResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		DeprecationMessage:  "The `groundcover_monitor` resource is deprecated. Use `groundcover_monitor_v2` instead, which provides a typed Terraform schema in place of the raw YAML blob.",
		MarkdownDescription: "**Deprecated:** use `groundcover_monitor_v2` (see monitor_v2.md) instead. groundcover Monitor resource managed via raw YAML.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Monitor identifier (UUID).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"monitor_yaml": schema.StringAttribute{
				MarkdownDescription: "The monitor definition in YAML format.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{},
			},
			"is_provisioned": monitorIsProvisionedAttribute(),
		},
	}
}

func (r *monitorResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(ApiClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected provider.ApiClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = client
	tflog.Info(ctx, "monitor resource configured successfully")
}

// buildCreateMonitorRequest converts user YAML into an SDK create request and applies provider-owned defaults.
func buildCreateMonitorRequest(ctx context.Context, monitorYaml string) (*models.CreateMonitorRequest, string, error) {
	normalizedApiYaml, err := NormalizeMonitorYaml(ctx, monitorYaml)
	if err != nil {
		return nil, "", fmt.Errorf("unable to normalize monitor YAML during Create: %w", err)
	}

	var createReq models.CreateMonitorRequest
	if err := yaml.Unmarshal([]byte(normalizedApiYaml), &createReq); err != nil {
		return nil, normalizedApiYaml, fmt.Errorf("unable to unmarshal monitor config into SDK request model: %w. YAML omitted for privacy", err)
	}
	isProvisioned := true
	createReq.IsProvisioned = &isProvisioned

	return &createReq, normalizedApiYaml, nil
}

// buildUpdateMonitorRequest converts user YAML into an SDK update request and applies provider-owned defaults.
func buildUpdateMonitorRequest(ctx context.Context, monitorYaml string) (*models.UpdateMonitorRequest, string, error) {
	normalizedApiYaml, err := NormalizeMonitorYaml(ctx, monitorYaml)
	if err != nil {
		return nil, "", fmt.Errorf("unable to normalize monitor YAML during Update: %w", err)
	}

	var updateReq models.UpdateMonitorRequest
	if err := yaml.Unmarshal([]byte(normalizedApiYaml), &updateReq); err != nil {
		return nil, normalizedApiYaml, fmt.Errorf("unable to unmarshal monitor config into SDK update request model: %w. YAML omitted for privacy", err)
	}
	updateReq.IsProvisioned = true

	return &updateReq, normalizedApiYaml, nil
}

func (r *monitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data monitorResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating monitor resource from YAML")

	userInputMonitorYaml := data.MonitorYaml.ValueString()

	// Log input YAML to show trailing newlines/multiline syntax
	tflog.Debug(ctx, "Monitor YAML normalization: Input YAML", map[string]interface{}{
		"input_yaml":      userInputMonitorYaml,
		"input_yaml_len":  len(userInputMonitorYaml),
		"has_trailing_nl": strings.HasSuffix(userInputMonitorYaml, "\n"),
	})

	createReq, normalizedApiYaml, err := buildCreateMonitorRequest(ctx, userInputMonitorYaml)
	if err != nil {
		resp.Diagnostics.AddError("YAML Request Error", fmt.Sprintf("Unable to build monitor create request: %s", err))
		return
	}

	// Log normalized YAML to show the transformation
	// Note: Keys are sorted alphabetically, so order may differ from input
	tflog.Debug(ctx, "Monitor YAML normalization: Normalized YAML", map[string]interface{}{
		"normalized_yaml":       normalizedApiYaml,
		"normalized_yaml_len":   len(normalizedApiYaml),
		"has_trailing_nl":       strings.HasSuffix(normalizedApiYaml, "\n"),
		"normalization_changed": userInputMonitorYaml != normalizedApiYaml,
		"note":                  "Keys are sorted alphabetically - all fields are preserved",
	})

	// Also log a summary showing key presence
	if strings.Contains(normalizedApiYaml, "title:") && strings.Contains(normalizedApiYaml, "thresholds:") {
		tflog.Debug(ctx, "Monitor YAML normalization: Verification - all expected keys present", map[string]interface{}{
			"has_title":      strings.Contains(normalizedApiYaml, "title:"),
			"has_thresholds": strings.Contains(normalizedApiYaml, "thresholds:"),
			"has_display":    strings.Contains(normalizedApiYaml, "display:"),
			"has_model":      strings.Contains(normalizedApiYaml, "model:"),
		})
	}

	tflog.Debug(ctx, "Creating monitor via SDK with unmarshalled request", map[string]any{"title_from_plan": createReq.Title})
	apiResp, err := r.client.CreateMonitor(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create monitor, got error: %s", err.Error()))
		return
	}

	if apiResp == nil || apiResp.MonitorID == "" {
		resp.Diagnostics.AddError("API Error", "Monitor creation response did not contain a MonitorID")
		return
	}

	data.Id = types.StringValue(apiResp.MonitorID)

	// Store the user's original YAML to avoid Terraform consistency check errors
	// The normalization will be handled in Read and ModifyPlan
	data.MonitorYaml = types.StringValue(userInputMonitorYaml)
	data.IsProvisioned = types.BoolValue(true)

	tflog.Trace(ctx, "Created monitor resource from YAML", map[string]interface{}{"id": data.Id.ValueString()})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Helper function to safely dereference a string pointer for logging
func derefString(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// detectAndHandleDrift performs drift detection between state and remote YAML
// Only updates state when there's actual semantic drift, not formatting differences
func (r *monitorResource) detectAndHandleDrift(ctx context.Context, data *monitorResourceModel, remoteYamlBytes []byte) {
	monitorId := data.Id.ValueString()
	stateYaml := data.MonitorYaml.ValueString()

	if stateYaml == "" || remoteYamlBytes == nil {
		return
	}

	remoteYaml := string(remoteYamlBytes)

	// Debug: Log the raw YAMLs being compared
	tflog.Debug(ctx, "Drift detection: Raw YAML comparison", map[string]interface{}{
		"id":              monitorId,
		"state_yaml":      stateYaml,
		"remote_yaml":     remoteYaml,
		"state_yaml_len":  len(stateYaml),
		"remote_yaml_len": len(remoteYaml),
	})

	// Filter remote YAML to only include keys that exist in the state
	// This prevents drift detection from triggering on server-added default fields
	filteredRemoteYaml, err := FilterYamlKeysBasedOnTemplate(ctx, remoteYaml, stateYaml)
	if err != nil {
		// If the error is due to unparseable state YAML, that's a more serious issue
		if strings.Contains(err.Error(), "failed to parse template YAML") {
			tflog.Error(ctx, "State YAML is unparseable - this indicates a serious issue", map[string]interface{}{
				"id":    monitorId,
				"error": err.Error(),
			})
			// For now, continue with fallback but this might warrant failing fast in the future
		}

		tflog.Warn(ctx, "Failed to filter remote YAML based on state template, using unfiltered remote YAML", map[string]interface{}{
			"id":    monitorId,
			"error": err.Error(),
		})
		filteredRemoteYaml = remoteYaml
	}

	// Normalize both YAMLs for comparison
	normalizedStateYaml, err := NormalizeMonitorYaml(ctx, stateYaml)
	if err != nil {
		tflog.Warn(ctx, "Failed to normalize state YAML", map[string]interface{}{
			"id":    monitorId,
			"error": err.Error(),
		})
		normalizedStateYaml = stateYaml
	}

	normalizedFilteredRemoteYaml, err := NormalizeMonitorYaml(ctx, filteredRemoteYaml)
	if err != nil {
		tflog.Warn(ctx, "Failed to normalize filtered remote YAML", map[string]interface{}{
			"id":    monitorId,
			"error": err.Error(),
		})
		normalizedFilteredRemoteYaml = filteredRemoteYaml
	}

	// Debug: Log normalized YAMLs and their lengths
	tflog.Debug(ctx, "Drift detection: After filtering and normalization", map[string]interface{}{
		"id":                             monitorId,
		"normalized_state_len":           len(normalizedStateYaml),
		"normalized_filtered_remote_len": len(normalizedFilteredRemoteYaml),
	})

	// Use semantic comparison to detect real drift vs formatting differences
	areSemanticallySame, err := CompareYamlSemantically(normalizedStateYaml, normalizedFilteredRemoteYaml)
	if err != nil {
		tflog.Warn(ctx, "Failed to perform semantic YAML comparison, falling back to string comparison", map[string]interface{}{
			"id":    monitorId,
			"error": err.Error(),
		})
		// Fallback to string comparison of normalized YAMLs
		areSemanticallySame = (normalizedStateYaml == normalizedFilteredRemoteYaml)
	}

	tflog.Debug(ctx, "Drift detection: Semantic comparison result", map[string]interface{}{
		"id":                    monitorId,
		"are_semantically_same": areSemanticallySame,
	})

	// Debug: Save YAMLs to temp files for comparison
	if !areSemanticallySame {
		tflog.Debug(ctx, "Drift detection: YAML content for debugging", map[string]interface{}{
			"id":                         monitorId,
			"normalized_state_yaml":      normalizedStateYaml,
			"normalized_filtered_remote": normalizedFilteredRemoteYaml,
		})
	}

	if areSemanticallySame {
		tflog.Debug(ctx, "No semantic drift detected between state and remote YAML", map[string]interface{}{
			"id": monitorId,
		})
		// Keep the current state YAML format since there's no semantic difference
		// This preserves the user's formatting preferences (e.g., multiline pipe syntax `|`)
		// Note: State may have different formatting (e.g., `title: |\n  value`) than remote
		// (e.g., `title: value`), but both normalize to the same semantic content, so no drift.
		return
	} else {
		tflog.Info(ctx, "Semantic configuration drift detected", map[string]interface{}{
			"id":                 monitorId,
			"state_yaml_length":  len(normalizedStateYaml),
			"remote_yaml_length": len(normalizedFilteredRemoteYaml),
		})

		// There's real drift - update state with the actual remote YAML
		// Use the raw remote YAML to preserve the server's format
		data.MonitorYaml = types.StringValue(remoteYaml)
		tflog.Debug(ctx, "Updated state with remote YAML due to drift", map[string]interface{}{
			"id": monitorId,
		})
	}
}

func (r *monitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data monitorResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	monitorId := data.Id.ValueString()
	tflog.Debug(ctx, "Reading monitor resource YAML", map[string]interface{}{"id": monitorId})

	remoteYamlBytes, err := r.client.GetMonitor(ctx, monitorId)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			tflog.Warn(ctx, fmt.Sprintf("Monitor %s not found (handled via ErrNotFound), removing from state", monitorId))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read monitor %s YAML, got error: %s", monitorId, err))
		return
	}

	tflog.Trace(ctx, "Read monitor resource YAML (confirmed existence)", map[string]interface{}{"id": monitorId})

	// Enhanced drift detection: compare remote state with user's original YAML
	r.detectAndHandleDrift(ctx, &data, remoteYamlBytes)

	data.IsProvisioned, err = refreshMonitorIsProvisioned(ctx, r.client, monitorId, data.IsProvisioned)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read monitor %s details, got error: %s", monitorId, err))
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *monitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan monitorResourceModel
	var state monitorResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)

	if resp.Diagnostics.HasError() {
		return
	}

	monitorId := state.Id.ValueString()
	tflog.Debug(ctx, "Updating monitor resource from YAML", map[string]interface{}{"id": monitorId})

	userInputMonitorYaml := plan.MonitorYaml.ValueString()
	updateReq, _, err := buildUpdateMonitorRequest(ctx, userInputMonitorYaml)
	if err != nil {
		resp.Diagnostics.AddError("YAML Request Error", fmt.Sprintf("Unable to build monitor update request for monitor %s: %s", monitorId, err))
		return
	}

	tflog.Debug(ctx, "Updating monitor via SDK with unmarshalled request", map[string]any{"id": monitorId, "title_from_yaml": derefString(updateReq.Title)})
	err = r.client.UpdateMonitor(ctx, monitorId, updateReq)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update monitor %s, got error: %s", monitorId, err.Error()))
		return
	}

	tflog.Trace(ctx, "Updated monitor resource from YAML", map[string]interface{}{"id": monitorId})

	updatedState := plan
	updatedState.Id = state.Id

	// Store the user's original YAML to avoid Terraform consistency check errors
	// The normalization will be handled in Read and ModifyPlan
	updatedState.MonitorYaml = types.StringValue(userInputMonitorYaml)
	updatedState.IsProvisioned = types.BoolValue(true)

	resp.Diagnostics.Append(resp.State.Set(ctx, &updatedState)...)
}

func (r *monitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data monitorResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	monitorId := data.Id.ValueString()
	tflog.Debug(ctx, "Deleting monitor resource", map[string]interface{}{"id": monitorId})

	err := r.client.DeleteMonitor(ctx, monitorId)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			tflog.Warn(ctx, fmt.Sprintf("DeleteMonitor returned ErrNotFound for %s, which should have been handled by the wrapper. Removing from state anyway.", monitorId))
		} else {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete monitor %s, got error: %s", monitorId, err))
			return
		}
	}

	tflog.Trace(ctx, "Deleted monitor resource", map[string]interface{}{"id": monitorId})
}

func (r *monitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *monitorResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		tflog.Debug(ctx, "ModifyPlan: Skipping custom YAML diff for new or destroyed resource.")
		return
	}

	var plannedYaml types.String
	diags := req.Plan.GetAttribute(ctx, path.Root("monitor_yaml"), &plannedYaml)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var stateYaml types.String
	diags = req.State.GetAttribute(ctx, path.Root("monitor_yaml"), &stateYaml)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if plannedYaml.IsNull() || plannedYaml.IsUnknown() || stateYaml.IsNull() || stateYaml.IsUnknown() {
		tflog.Debug(ctx, "ModifyPlan: Planned or State YAML is null/unknown, skipping custom diff.")
		return
	}

	plannedYamlString := plannedYaml.ValueString()
	stateYamlString := stateYaml.ValueString()

	if plannedYamlString == stateYamlString {
		tflog.Debug(ctx, "ModifyPlan: Raw YAML strings are identical.")
		return
	}

	// Filter state YAML to only include keys that exist in the planned YAML
	// This prevents ModifyPlan from triggering on server-added default fields
	filteredStateYaml, err := FilterYamlKeysBasedOnTemplate(ctx, stateYamlString, plannedYamlString)
	if err != nil {
		// If the error is due to unparseable planned YAML, that's concerning
		if strings.Contains(err.Error(), "failed to parse template YAML") {
			tflog.Error(ctx, "ModifyPlan: Planned YAML is unparseable - this indicates a serious issue", map[string]interface{}{
				"error": err.Error(),
			})
			// For now, continue with fallback but this might warrant failing fast in the future
		}

		tflog.Warn(ctx, "ModifyPlan: Failed to filter state YAML based on planned template, using unfiltered state YAML", map[string]interface{}{
			"error": err.Error(),
		})
		filteredStateYaml = stateYamlString
	}

	// Normalize both YAMLs for comparison
	normalizedPlannedYaml, err := NormalizeMonitorYaml(ctx, plannedYamlString)
	if err != nil {
		tflog.Warn(ctx, "ModifyPlan: Failed to normalize planned YAML", map[string]interface{}{
			"error": err.Error(),
		})
		normalizedPlannedYaml = plannedYamlString
	}

	normalizedFilteredStateYaml, err := NormalizeMonitorYaml(ctx, filteredStateYaml)
	if err != nil {
		tflog.Warn(ctx, "ModifyPlan: Failed to normalize filtered state YAML", map[string]interface{}{
			"error": err.Error(),
		})
		normalizedFilteredStateYaml = filteredStateYaml
	}

	// Use semantic comparison to detect real changes vs formatting differences
	areSemanticallySame, err := CompareYamlSemantically(normalizedPlannedYaml, normalizedFilteredStateYaml)
	if err != nil {
		tflog.Warn(ctx, "ModifyPlan: Failed to perform semantic YAML comparison, allowing update", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}

	if areSemanticallySame {
		tflog.Info(ctx, "ModifyPlan: YAMLs are semantically identical. Suppressing diff.")
		// Keep the state YAML to suppress the diff since they're semantically the same
		diags := resp.Plan.SetAttribute(ctx, path.Root("monitor_yaml"), stateYaml)
		resp.Diagnostics.Append(diags...)
	} else {
		tflog.Info(ctx, "ModifyPlan: YAMLs have semantic differences. Plan will proceed with update.")
	}
}
