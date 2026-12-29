// Copyright groundcover 2024
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	// Validator imports
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	// SDK Imports
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &policyResource{}
var _ resource.ResourceWithConfigure = &policyResource{}

var _ resource.ResourceWithImportState = &policyResource{}
var _ resource.ResourceWithUpgradeState = &policyResource{}

// policyResource defines the resource implementation.
type policyResource struct {
	client ApiClient // Removed unused 'version' field
}

// policyResourceModel describes the resource data model.
type policyResourceModel struct {
	ID                 types.String `tfsdk:"id"`
	UUID               types.String `tfsdk:"uuid"`
	Name               types.String `tfsdk:"name"`
	Role               types.Map    `tfsdk:"role"`
	FeaturePermissions types.Map    `tfsdk:"feature_permissions"`
	Description        types.String `tfsdk:"description"`
	ClaimRole          types.String `tfsdk:"claim_role"`
	DataScope          types.Object `tfsdk:"data_scope"`
	SensitiveAccess    types.Bool   `tfsdk:"sensitive_access"`
	RevisionNumber     types.Int64  `tfsdk:"revision_number"`
	ReadOnly           types.Bool   `tfsdk:"read_only"`
	Deprecated         types.Bool   `tfsdk:"deprecated"`
	IsSystemDefined    types.Bool   `tfsdk:"is_system_defined"`
}

// dataScopeModel maps the data_scope block schema.
// Matches models.DataScope
type dataScopeModel struct {
	Simple   types.Object `tfsdk:"simple"`
	Advanced types.Object `tfsdk:"advanced"`
}

// groupModel maps the group schema used for both simple and advanced data scopes.
// Matches models.Group
type groupModel struct {
	Operator   types.String `tfsdk:"operator"`
	Conditions types.List   `tfsdk:"conditions"`
	Disabled   types.Bool   `tfsdk:"disabled"`
}

// advancedDataScopeModel maps the advanced block schema within data_scope.
// Matches models.AdvancedDataScope
type advancedDataScopeModel struct {
	CloudCost types.Object `tfsdk:"cloud_cost"`
	Dbm       types.Object `tfsdk:"dbm"`
	Events    types.Object `tfsdk:"events"`
	Logs      types.Object `tfsdk:"logs"`
	Metrics   types.Object `tfsdk:"metrics"`
	Monitors  types.Object `tfsdk:"monitors"`
	Rum       types.Object `tfsdk:"rum"`
	Traces    types.Object `tfsdk:"traces"`
	Workloads types.Object `tfsdk:"workloads"`
}

// conditionModel maps the conditions block schema.
// Matches sdkmodels.Condition
type conditionModel struct {
	Key     types.String `tfsdk:"key"`
	Origin  types.String `tfsdk:"origin"`
	Type    types.String `tfsdk:"type"`
	Filters types.List   `tfsdk:"filters"`
}

// filtersModel maps the filters block schema.
// Matches sdkmodels.Filter
type filtersModel struct {
	Op    types.String `tfsdk:"op"`
	Value types.String `tfsdk:"value"`
}

// Define nested schema for the 'filters' block
var filtersNestedSchema = schema.NestedAttributeObject{
	Attributes: map[string]schema.Attribute{
		"op": schema.StringAttribute{
			MarkdownDescription: "The filter operation (e.g., 'match').",
			Required:            true,
		},
		"value": schema.StringAttribute{
			MarkdownDescription: "The value to filter on.",
			Required:            true,
		},
	},
}

// Define nested schema for the 'conditions' block (used in ListNestedAttribute)
var conditionNestedSchema = schema.NestedAttributeObject{
	Attributes: map[string]schema.Attribute{
		"key": schema.StringAttribute{
			MarkdownDescription: "The key for the condition (e.g., 'environment').",
			Required:            true,
		},
		"origin": schema.StringAttribute{
			MarkdownDescription: "The origin of the key.",
			Required:            true,
		},
		"type": schema.StringAttribute{
			MarkdownDescription: "The type of the key.",
			Required:            true,
		},
		"filters": schema.ListNestedAttribute{
			MarkdownDescription: "List of filter criteria for the condition.",
			Required:            true,
			NestedObject:        filtersNestedSchema,
		},
	},
}

// Define the group schema used for advanced data scope data types
func groupSchemaAttributes(conditionValidators ...validator.List) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"operator": schema.StringAttribute{
			MarkdownDescription: "Logical operator (e.g., 'and', 'or').",
			Required:            true,
		},
		"conditions": schema.ListNestedAttribute{
			MarkdownDescription: "List of conditions for the data scope.",
			Required:            true,
			NestedObject:        conditionNestedSchema,
			Validators:          conditionValidators,
		},
		"disabled": schema.BoolAttribute{
			MarkdownDescription: "Whether this data type is disabled (no data access). When true, users have no access to this data type.",
			Optional:            true,
		},
	}
}

func NewPolicyResource() resource.Resource {
	return &policyResource{}
}

func (r *policyResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_policy"
}

func (r *policyResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a groundcover RBAC policy.",
		Version:             1,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The unique identifier (ID) of the policy. Same as UUID.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"uuid": schema.StringAttribute{
				MarkdownDescription: "The unique identifier (UUID) of the policy.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the policy.",
				Required:            true,
			},
			"role": schema.MapAttribute{
				MarkdownDescription: "The map key sets the policy's baseline role (`no_access`, `read`, `write`, or `admin`). The backend ignores the value. Use `role = { no_access = \"no_access\" }` to grant only the features specified in `feature_permissions`. Users need `groundcover_app = \"view\"` to open the groundcover UI. Data scope is configured separately.",
				ElementType:         types.StringType,
				Required:            true,
				Validators: []validator.Map{
					mapvalidator.KeysAre(stringvalidator.OneOf("no_access", "read", "write", "admin")),
				},
			},
			"feature_permissions": schema.MapAttribute{
				MarkdownDescription: "Feature permission overrides for the policy role. Each feature supports a subset of `no_access`, `view`, and `edit`. A configured map replaces all overrides. Use `{}` to restore role defaults for all features. Omit the attribute to preserve existing overrides.",
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				Validators: []validator.Map{
					mapvalidator.ValueStringsAre(stringvalidator.OneOf("no_access", "view", "edit")),
				},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "A description for the policy.",
				Optional:            true,
			},
			"claim_role": schema.StringAttribute{
				MarkdownDescription: "SSO Role claim name used for mapping.",
				Optional:            true,
			},
			"sensitive_access": schema.BoolAttribute{
				MarkdownDescription: "Whether this policy can reveal log attributes marked with `sensitive()` within its data scope. Defaults to false on creation. Omit to preserve the current grant on update.",
				Optional:            true,
				Computed:            true,
			},
			"data_scope": schema.SingleNestedAttribute{
				MarkdownDescription: "Defines the data scope restrictions for the policy. At most one of 'simple' or 'advanced' may be specified. Omitting data_scope, or providing an empty block, means no data restrictions (access to all data).",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"simple": schema.SingleNestedAttribute{
						MarkdownDescription: "Applies a single set of filtering rules to all data types. Any simple scope condition hides all Cloud Cost data.",
						Optional:            true,
						Attributes:          groupSchemaAttributes(),
					},
					"advanced": schema.SingleNestedAttribute{
						MarkdownDescription: "Advanced data scope configuration. Allows per-data-type filtering rules for fine-grained access control.",
						Optional:            true,
						Attributes: map[string]schema.Attribute{
							"cloud_cost": schema.SingleNestedAttribute{
								MarkdownDescription: "Cloud Cost access is all or nothing. Use `conditions = []` and set `disabled = true` to deny access. Omit this group to allow all Cloud Cost data.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(listvalidator.SizeAtMost(0)),
							},
							"dbm": schema.SingleNestedAttribute{
								MarkdownDescription: "Filter Database Monitoring (DBM) data by `cluster`, `environment`, or `namespace`. Set `disabled = true` to deny access. The `metrics` scope no longer limits DBM data. Omitting `dbm` leaves DBM data unrestricted.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
							"events": schema.SingleNestedAttribute{
								MarkdownDescription: "Data scope rules for events.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
							"logs": schema.SingleNestedAttribute{
								MarkdownDescription: "Data scope rules for logs.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
							"metrics": schema.SingleNestedAttribute{
								MarkdownDescription: "Data scope rules for metrics.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
							"monitors": schema.SingleNestedAttribute{
								MarkdownDescription: "Filter monitor issues, instances, and labels by `cluster`, `environment`, or `namespace`. Omit this group to leave that data unrestricted or set `disabled = true` to hide it. Users with Monitors access can still read monitor definitions and queries. To deny access to the Monitors feature, set `monitors = \"no_access\"` in `feature_permissions`.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
							"rum": schema.SingleNestedAttribute{
								MarkdownDescription: "Data scope rules for Real User Monitoring (RUM). Set disabled to true to deny RUM data access. Omitting this scope leaves RUM data unrestricted.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
							"traces": schema.SingleNestedAttribute{
								MarkdownDescription: "Data scope rules for traces.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
							"workloads": schema.SingleNestedAttribute{
								MarkdownDescription: "Data scope rules for workloads.",
								Optional:            true,
								Attributes:          groupSchemaAttributes(),
							},
						},
					},
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
			},
			"revision_number": schema.Int64Attribute{
				MarkdownDescription: "Revision number of the policy, used for concurrency control.",
				Computed:            true,
			},
			"read_only": schema.BoolAttribute{
				MarkdownDescription: "Indicates if the policy is read-only (managed internally).",
				Computed:            true,
			},
			"deprecated": schema.BoolAttribute{
				MarkdownDescription: "Indicates if the policy is deprecated.",
				Computed:            true,
			},
			"is_system_defined": schema.BoolAttribute{
				MarkdownDescription: "Indicates if the policy is system-defined.",
				Computed:            true,
			},
		},
	}
}

// Configure retrieves the provider configuration and sets up the resource client.
func (r *policyResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		// Provider specific data logic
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
	tflog.Info(ctx, "Policy resource configured successfully")
}

// --- CRUD Operations ---

// Create creates the policy resource.
func (r *policyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan policyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate data_scope configuration
	if !validateDataScopeConfiguration(ctx, plan.DataScope, &resp.Diagnostics) {
		return
	}

	apiRequest, diags := mapPolicyModelToApiCreateRequest(ctx, plan, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "CreatePolicy SDK Call Request constructed", map[string]any{"name": apiRequest.Name})
	apiResponse, err := r.client.CreatePolicy(ctx, apiRequest)
	if err != nil {
		policyNameForError := "<nil>"
		if apiRequest.Name != nil {
			policyNameForError = *apiRequest.Name
		}
		resp.Diagnostics.AddError("SDK Client Create Error", fmt.Sprintf("failed to create policy '%s': %s", policyNameForError, err.Error()))
		return
	}
	tflog.Info(ctx, "Policy created successfully via SDK", map[string]any{"uuid": apiResponse.UUID})

	// Update state with computed values from SDK response
	plan.ID = types.StringValue(apiResponse.UUID)
	plan.UUID = types.StringValue(apiResponse.UUID)
	plan.RevisionNumber = types.Int64Value(int64(apiResponse.RevisionNumber))

	if apiResponse.ReadOnly != nil {
		plan.ReadOnly = types.BoolValue(*apiResponse.ReadOnly)
	} else {
		// Default to false if API doesn't return it, or handle as appropriate
		// For a computed field, it must be set to a known value.
		plan.ReadOnly = types.BoolValue(false)
	}

	// Since 'Deprecated' and 'IsSystemDefined' are not in the CreatePolicy response model,
	// we must set them to a known value. Defaulting to false.
	// Ideally, these would come from the API or be handled by a subsequent Read if truly server-computed.
	plan.Deprecated = types.BoolValue(false)
	plan.IsSystemDefined = types.BoolValue(false)

	// Also populate other fields that might be returned by the API and are in the model
	// Name is in the request, but ensure it's also in the plan from apiResponse if it can change (e.g. casing)
	if apiResponse.Name != nil {
		plan.Name = types.StringValue(*apiResponse.Name)
	}
	// Description
	if apiResponse.Description != "" { // Assuming Description is string, not *string in API response based on Policy struct
		plan.Description = types.StringValue(apiResponse.Description)
	} else if plan.Description.IsUnknown() { // Only set to null if it was optional and not provided
		plan.Description = types.StringNull()
	}
	// ClaimRole
	if apiResponse.ClaimRole != "" { // Assuming ClaimRole is string
		plan.ClaimRole = types.StringValue(apiResponse.ClaimRole)
	} else if plan.ClaimRole.IsUnknown() {
		plan.ClaimRole = types.StringNull()
	}
	diags = mapPolicyApiResponseToModel(ctx, *apiResponse, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read reads the policy resource configuration.
func (r *policyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state policyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	policyUUID := state.ID.ValueString()
	tflog.Debug(ctx, "GetPolicy SDK Call Request", map[string]any{"uuid": policyUUID})
	apiResponse, err := r.client.GetPolicy(ctx, policyUUID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			tflog.Warn(ctx, "Policy not found via SDK, removing from state", map[string]any{"uuid": policyUUID})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("SDK Client Read Error", fmt.Sprintf("Failed to read policy %s: %s", policyUUID, err.Error()))
		return
	}
	tflog.Debug(ctx, "Policy read successfully via SDK", map[string]any{"uuid": apiResponse.UUID})

	// Update state from SDK Response
	diags := mapPolicyApiResponseToModel(ctx, *apiResponse, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return // Stop if mapping fails
	}

	tflog.Info(ctx, "Updating policy state after read", map[string]any{"uuid": state.UUID.ValueString()})
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update updates the policy resource.
func (r *policyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state policyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate data_scope configuration
	if !validateDataScopeConfiguration(ctx, plan.DataScope, &resp.Diagnostics) {
		return
	}

	policyUUID := state.ID.ValueString()

	// First, read the current state from the API to get the latest revision number
	// This prevents concurrency conflicts when the resource was modified externally
	tflog.Debug(ctx, "Reading current policy state before update to get latest revision", map[string]any{"uuid": policyUUID})
	apiCurrentState, err := r.client.GetPolicy(ctx, policyUUID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			resp.Diagnostics.AddError("SDK Not Found Error", fmt.Sprintf("Failed to read policy %s before update because it was not found. It may have been deleted externally.", policyUUID))
		} else {
			resp.Diagnostics.AddError("SDK Client Read Error", fmt.Sprintf("Failed to read current policy state %s before update: %s", policyUUID, err.Error()))
		}
		return
	}

	// Use the current revision number from the API for the update request
	apiRequest, diags := mapPolicyModelToApiUpdateRequest(ctx, plan, req.Config, apiCurrentState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "UpdatePolicy SDK Call Request constructed", map[string]any{"uuid": policyUUID, "revision": apiRequest.CurrentRevision})
	apiResponse, err := r.client.UpdatePolicy(ctx, policyUUID, apiRequest)
	if err != nil {
		// Add specific check for ReadOnly error if the wrapper returns it
		if errors.Is(err, ErrReadOnly) {
			resp.Diagnostics.AddError("SDK Policy ReadOnly Error", fmt.Sprintf("Failed to update policy %s because it is read-only.", policyUUID))
		} else if errors.Is(err, ErrConcurrency) {
			resp.Diagnostics.AddError("SDK Concurrency Error", fmt.Sprintf("Failed to update policy %s due to revision mismatch. Please refresh state and try again.", policyUUID))
		} else if errors.Is(err, ErrNotFound) {
			resp.Diagnostics.AddError("SDK Not Found Error", fmt.Sprintf("Failed to update policy %s because it was not found. It may have been deleted externally.", policyUUID))
		} else {
			resp.Diagnostics.AddError("SDK Client Update Error", fmt.Sprintf("Failed to update policy %s: %s", policyUUID, err.Error()))
		}
		return
	}
	tflog.Info(ctx, "Policy updated successfully via SDK", map[string]any{"uuid": apiResponse.UUID})

	// Update state (plan) from SDK Response
	// Preserve UUID from state, as it's the identifier and shouldn't change.
	plan.ID = state.ID
	plan.UUID = state.UUID

	// Populate known fields from the API response into the plan.
	// RevisionNumber is critical after an update.
	plan.RevisionNumber = types.Int64Value(int64(apiResponse.RevisionNumber))

	if apiResponse.ReadOnly != nil {
		plan.ReadOnly = types.BoolValue(*apiResponse.ReadOnly)
	} else {
		// Default to false if API doesn't return it. This is a computed field.
		plan.ReadOnly = types.BoolValue(false)
	}

	// Since 'Deprecated' and 'IsSystemDefined' are not in the Policy response model,
	// set them to known default values (e.g., false). They were part of the plan,
	// and if the API doesn't modify/return them, their state from the plan might be stale
	// or they should be refreshed via a Read. For now, ensure they are known.
	// If these were intended to be updated by the user via the plan, their values from 'plan' would be used.
	// However, they are Computed, so we must set them.
	// If the prior plan had them as true, and API doesn't touch them, this would revert them.
	// This suggests they should ideally be fully managed by API response or Read, not defaulted here unless appropriate.
	// For now, to avoid "unknown" error, we set a default. The Read method should be the source of truth.
	plan.Deprecated = types.BoolValue(false)      // Or plan.Deprecated if we want to preserve planned value and API doesn't dictate it.
	plan.IsSystemDefined = types.BoolValue(false) // Or plan.IsSystemDefined for same reason.

	// Update other fields from the API response that might have changed server-side
	if apiResponse.Name != nil {
		plan.Name = types.StringValue(*apiResponse.Name) // Update name from API response
	} else if plan.Name.IsUnknown() {
		// This case should ideally not happen if Name is required and returned.
		plan.Name = types.StringNull()
	}

	if apiResponse.Description != "" { // Assuming Description is string
		plan.Description = types.StringValue(apiResponse.Description)
	} else if plan.Description.IsUnknown() { // Preserve planned optional value if API returns empty
		plan.Description = types.StringNull()
	}

	if apiResponse.ClaimRole != "" { // Assuming ClaimRole is string
		plan.ClaimRole = types.StringValue(apiResponse.ClaimRole)
	} else if plan.ClaimRole.IsUnknown() { // Preserve planned optional value if API returns empty
		plan.ClaimRole = types.StringNull()
	}

	diags = mapPolicyApiResponseToModel(ctx, *apiResponse, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "Saving updated policy to state", map[string]any{"uuid": plan.UUID.ValueString()})
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete deletes the policy resource.
func (r *policyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state policyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	policyUUID := state.ID.ValueString()
	tflog.Debug(ctx, "DeletePolicy SDK Call Request", map[string]any{"uuid": policyUUID})
	err := r.client.DeletePolicy(ctx, policyUUID)
	if err != nil {
		// ErrNotFound is handled by the wrapper for idempotency (returns nil)
		// Check for other specific errors like ReadOnly
		if errors.Is(err, ErrReadOnly) {
			resp.Diagnostics.AddError("SDK Policy ReadOnly Error", fmt.Sprintf("Failed to delete policy %s because it is read-only.", policyUUID))
			return // Keep in state if delete fails because it's read-only
		} else {
			// Use the error returned by the wrapper (which could be nil for NotFound)
			resp.Diagnostics.AddError("SDK Client Delete Error", fmt.Sprintf("Failed to delete policy %s: %s", policyUUID, err.Error()))
			return // Keep in state if delete fails unexpectedly
		}
	}

	tflog.Info(ctx, "Policy deleted successfully via SDK (or was already gone)", map[string]any{"uuid": policyUUID})
	// Terraform automatically removes the resource from state when Delete returns no error.
}

// --- Helper Functions for Validation ---

// validateDataScopeConfiguration validates that data_scope has at most one of simple or advanced specified.
// An empty data_scope block (neither simple nor advanced) is valid and means no data restrictions (allow all),
// same as omitting data_scope entirely.
func validateDataScopeConfiguration(ctx context.Context, dataScope types.Object, diags *diag.Diagnostics) bool {
	if dataScope.IsNull() || dataScope.IsUnknown() {
		return true // No validation needed if data_scope is not specified
	}

	var dataScopePlan dataScopeModel
	diags.Append(dataScope.As(ctx, &dataScopePlan, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return false
	}

	simpleSpecified := !dataScopePlan.Simple.IsNull() && !dataScopePlan.Simple.IsUnknown()
	advancedSpecified := !dataScopePlan.Advanced.IsNull() && !dataScopePlan.Advanced.IsUnknown()

	if simpleSpecified && advancedSpecified {
		diags.AddError(
			"Invalid Data Scope Configuration",
			"data_scope cannot have both 'simple' and 'advanced' specified. Please specify only one.",
		)
		return false
	}

	return true
}

// --- Helper Functions for Mapping ---

// Read config because the plan may contain overrides adopted from the API.
func configuredFeaturePermissions(ctx context.Context, config tfsdk.Config) (models.Permissions, diag.Diagnostics) {
	var configured types.Map
	diags := config.GetAttribute(ctx, path.Root("feature_permissions"), &configured)
	if diags.HasError() || configured.IsNull() {
		return nil, diags
	}
	var permissions models.Permissions
	diags.Append(configured.ElementsAs(ctx, &permissions, false)...)
	return permissions, diags
}

// mapPolicyModelToApiCreateRequest converts Terraform model to SDK request struct for Create.
func mapPolicyModelToApiCreateRequest(ctx context.Context, plan policyResourceModel, config tfsdk.Config) (*models.CreatePolicyRequest, diag.Diagnostics) {
	permissions, diags := configuredFeaturePermissions(ctx, config)
	if diags.HasError() {
		return nil, diags
	}
	apiRequest := &models.CreatePolicyRequest{
		FeaturePermissions: permissions,
		Name:               plan.Name.ValueStringPointer(),
		Description:        plan.Description.ValueString(),
		ClaimRole:          plan.ClaimRole.ValueString(),
		SensitiveAccess:    plan.SensitiveAccess.ValueBool(),
	}

	// Map 'role' (sdkmodels.RoleMap is map[string]string)
	if !plan.Role.IsNull() && !plan.Role.IsUnknown() {
		roleMap := make(models.RoleMap)
		diags.Append(plan.Role.ElementsAs(ctx, &roleMap, false)...)
		if diags.HasError() {
			return nil, diags
		}
		apiRequest.Role = roleMap
	} else {
		// If role is not specified or null in plan, what should be sent? Empty map or nil?
		// Based on CreatePolicyRequest, Role is RoleMap (map[string]string), not *RoleMap.
		// So, an empty map is appropriate if it's optional and not set.
		apiRequest.Role = make(models.RoleMap) // Send empty map if not specified
	}

	// Map 'data_scope'
	apiDataScope, dsDiags := mapModelDataScopeToApiDataScope(ctx, plan.DataScope)
	diags.Append(dsDiags...)
	if diags.HasError() {
		return nil, diags
	}
	// If apiDataScope is not nil, dereference it and assign the struct value.
	if apiDataScope != nil {
		apiRequest.DataScope = apiDataScope // Restore dereference
	}
	// If apiDataScope is nil, apiRequest.DataScope retains its zero-value struct

	return apiRequest, diags
}

// mapPolicyModelToApiUpdateRequest converts Terraform model to SDK request struct for Update.
func mapPolicyModelToApiUpdateRequest(ctx context.Context, plan policyResourceModel, config tfsdk.Config, current *models.Policy) (*models.UpdatePolicyRequest, diag.Diagnostics) {
	permissions, diags := configuredFeaturePermissions(ctx, config)
	if diags.HasError() {
		return nil, diags
	}
	apiRequest := &models.UpdatePolicyRequest{
		FeaturePermissions: permissions,
		Name:               plan.Name.ValueStringPointer(),
		Description:        plan.Description.ValueString(),
		ClaimRole:          plan.ClaimRole.ValueString(),
		CurrentRevision:    current.RevisionNumber,
		SensitiveAccess:    plan.SensitiveAccess.ValueBool(),
	}

	// Terraform leaves an omitted computed grant unknown during an update.
	// Preserve the grant from the same revision used for optimistic locking.
	if plan.SensitiveAccess.IsUnknown() || plan.SensitiveAccess.IsNull() {
		apiRequest.SensitiveAccess = current.SensitiveAccess
	}

	// Map 'role' (sdkmodels.RoleMap is map[string]string)
	roleMap := models.RoleMap{}
	if !plan.Role.IsNull() && !plan.Role.IsUnknown() {
		diags.Append(plan.Role.ElementsAs(ctx, &roleMap, false)...)
		if diags.HasError() {
			return nil, diags
		}
		apiRequest.Role = roleMap // Assign directly
	} else {
		apiRequest.Role = models.RoleMap{} // Ensure non-nil map
	}

	// Map 'data_scope'
	apiDataScope, dsDiags := mapModelDataScopeToApiDataScope(ctx, plan.DataScope)
	diags.Append(dsDiags...)
	if diags.HasError() {
		return nil, diags
	}
	// If apiDataScope is not nil, dereference it and assign the struct value.
	if apiDataScope != nil {
		apiRequest.DataScope = apiDataScope // Restore dereference
	}
	// If apiDataScope is nil, apiRequest.DataScope retains its zero-value struct

	tflog.Debug(ctx, "Mapped update request from plan", map[string]any{"revision": apiRequest.CurrentRevision})
	return apiRequest, diags
}

// mapModelDataScopeToApiDataScope converts the Terraform data_scope object to the SDK *sdkmodels.DataScope struct.
func mapModelDataScopeToApiDataScope(ctx context.Context, modelDataScope types.Object) (*models.DataScope, diag.Diagnostics) {
	var diags diag.Diagnostics

	if modelDataScope.IsNull() || modelDataScope.IsUnknown() {
		return nil, diags // No data scope configured or known yet
	}

	var dataScopePlan dataScopeModel
	conversionDiags := modelDataScope.As(ctx, &dataScopePlan, basetypes.ObjectAsOptions{})
	diags.Append(conversionDiags...)
	if diags.HasError() {
		return nil, diags
	}

	apiDataScope := &models.DataScope{} // Initialize with SDK type

	// Map 'simple' scope
	if !dataScopePlan.Simple.IsNull() && !dataScopePlan.Simple.IsUnknown() {
		apiDataScope.Simple = mapGroupModelToApiGroup(ctx, dataScopePlan.Simple, &diags)
		if diags.HasError() {
			return nil, diags
		}
	}

	// Map 'advanced' scope
	if !dataScopePlan.Advanced.IsNull() && !dataScopePlan.Advanced.IsUnknown() {
		var advancedPlan advancedDataScopeModel
		conversionDiags = dataScopePlan.Advanced.As(ctx, &advancedPlan, basetypes.ObjectAsOptions{})
		diags.Append(conversionDiags...)
		if diags.HasError() {
			return nil, diags
		}

		apiAdvancedScope := &models.AdvancedDataScope{}

		// Map each configured data type group.
		if !advancedPlan.CloudCost.IsNull() && !advancedPlan.CloudCost.IsUnknown() {
			apiAdvancedScope.CloudCost = mapGroupModelToApiGroup(ctx, advancedPlan.CloudCost, &diags)
		}
		if !advancedPlan.Dbm.IsNull() && !advancedPlan.Dbm.IsUnknown() {
			apiAdvancedScope.Dbm = mapGroupModelToApiGroup(ctx, advancedPlan.Dbm, &diags)
		}
		if !advancedPlan.Events.IsNull() && !advancedPlan.Events.IsUnknown() {
			apiAdvancedScope.Events = mapGroupModelToApiGroup(ctx, advancedPlan.Events, &diags)
		}
		if !advancedPlan.Logs.IsNull() && !advancedPlan.Logs.IsUnknown() {
			apiAdvancedScope.Logs = mapGroupModelToApiGroup(ctx, advancedPlan.Logs, &diags)
		}
		if !advancedPlan.Metrics.IsNull() && !advancedPlan.Metrics.IsUnknown() {
			apiAdvancedScope.Metrics = mapGroupModelToApiGroup(ctx, advancedPlan.Metrics, &diags)
		}
		if !advancedPlan.Monitors.IsNull() && !advancedPlan.Monitors.IsUnknown() {
			apiAdvancedScope.Monitors = mapGroupModelToApiGroup(ctx, advancedPlan.Monitors, &diags)
		}
		if !advancedPlan.Rum.IsNull() && !advancedPlan.Rum.IsUnknown() {
			apiAdvancedScope.Rum = mapGroupModelToApiGroup(ctx, advancedPlan.Rum, &diags)
		}
		if !advancedPlan.Traces.IsNull() && !advancedPlan.Traces.IsUnknown() {
			apiAdvancedScope.Traces = mapGroupModelToApiGroup(ctx, advancedPlan.Traces, &diags)
		}
		if !advancedPlan.Workloads.IsNull() && !advancedPlan.Workloads.IsUnknown() {
			apiAdvancedScope.Workloads = mapGroupModelToApiGroup(ctx, advancedPlan.Workloads, &diags)
		}

		if diags.HasError() {
			return nil, diags
		}

		apiDataScope.Advanced = apiAdvancedScope // Assign pointer
	}

	// If no scopes were actually mapped (e.g., both simple and advanced are null), return nil
	if apiDataScope.Simple == nil && apiDataScope.Advanced == nil {
		return nil, diags
	}

	return apiDataScope, diags
}

// mapGroupModelToApiGroup converts a Terraform group object to SDK Group struct.
// This is used for both simple scope and advanced scope data type groups.
func mapGroupModelToApiGroup(ctx context.Context, groupObj types.Object, diags *diag.Diagnostics) *models.Group {
	if groupObj.IsNull() || groupObj.IsUnknown() {
		return nil
	}

	var groupPlan groupModel
	conversionDiags := groupObj.As(ctx, &groupPlan, basetypes.ObjectAsOptions{})
	diags.Append(conversionDiags...)
	if diags.HasError() {
		return nil
	}

	apiGroup := &models.Group{
		Operator: models.GroupOp(groupPlan.Operator.ValueString()),
		Disabled: groupPlan.Disabled.ValueBool(),
	}

	// Map conditions - early exit if null/unknown
	if groupPlan.Conditions.IsNull() || groupPlan.Conditions.IsUnknown() {
		apiGroup.Conditions = make([]*models.Condition, 0)
		return apiGroup
	}

	conditionsPlan := make([]conditionModel, 0, len(groupPlan.Conditions.Elements()))
	diags.Append(groupPlan.Conditions.ElementsAs(ctx, &conditionsPlan, false)...)
	if diags.HasError() {
		return nil
	}

	apiGroup.Conditions = make([]*models.Condition, len(conditionsPlan))
	for i, condPlan := range conditionsPlan {
		apiCondition := &models.Condition{
			Key:    condPlan.Key.ValueString(),
			Origin: condPlan.Origin.ValueString(),
			Type:   condPlan.Type.ValueString(),
		}

		// Map filters - early continue if null/unknown/empty
		if condPlan.Filters.IsNull() || condPlan.Filters.IsUnknown() || len(condPlan.Filters.Elements()) == 0 {
			apiCondition.Filters = make([]*models.Filter, 0)
			apiGroup.Conditions[i] = apiCondition
			continue
		}

		filtersPlan := make([]filtersModel, 0, len(condPlan.Filters.Elements()))
		conversionDiags := condPlan.Filters.ElementsAs(ctx, &filtersPlan, false)
		diags.Append(conversionDiags...)
		if diags.HasError() {
			return nil
		}

		apiCondition.Filters = make([]*models.Filter, len(filtersPlan))
		for j, filterPlan := range filtersPlan {
			apiCondition.Filters[j] = &models.Filter{
				Op:    models.Op(filterPlan.Op.ValueString()),
				Value: filterPlan.Value.ValueString(),
			}
		}
		apiGroup.Conditions[i] = apiCondition
	}

	return apiGroup
}

// mapPolicyApiResponseToModel maps the *sdkmodels.Policy from an API response
// back into the Terraform state model (*policyResourceModel).
func mapPolicyApiResponseToModel(ctx context.Context, apiResponse models.Policy, state *policyResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	tflog.Debug(ctx, "Mapping SDK Policy response to Terraform model", map[string]any{"uuid": apiResponse.UUID})

	state.SensitiveAccess = types.BoolValue(apiResponse.SensitiveAccess)
	state.ID = types.StringValue(apiResponse.UUID)
	state.UUID = types.StringValue(apiResponse.UUID)
	if apiResponse.Name != nil {
		state.Name = types.StringValue(*apiResponse.Name)
	} else {
		// Name is required in the SDK model, but handle defensively
		state.Name = types.StringNull()
		// diags.AddWarning("API Response Warning", "Policy Name was unexpectedly nil in API response.")
	}

	permissions := apiResponse.FeaturePermissions
	if permissions == nil {
		permissions = models.Permissions{}
	}
	featurePermissions, permissionDiags := types.MapValueFrom(ctx, types.StringType, permissions)
	state.FeaturePermissions = featurePermissions
	diags.Append(permissionDiags...)
	return diags
}

func (r *policyResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: &schema.Schema{
				Attributes: map[string]schema.Attribute{
					"uuid": schema.StringAttribute{
						Computed: true,
					},
					"name": schema.StringAttribute{
						Required: true,
					},
					"role": schema.MapAttribute{
						ElementType: types.StringType,
						Required:    true,
					},
					"description": schema.StringAttribute{
						Optional: true,
					},
					"claim_role": schema.StringAttribute{
						Optional: true,
					},
					"data_scope": schema.SingleNestedAttribute{
						Optional: true,
						Attributes: map[string]schema.Attribute{
							"simple": schema.SingleNestedAttribute{
								Optional: true,
								Attributes: map[string]schema.Attribute{
									"operator": schema.StringAttribute{
										Required: true,
									},
									"disabled": schema.BoolAttribute{
										Optional: true,
									},
									"conditions": schema.ListNestedAttribute{
										Required: true,
										NestedObject: schema.NestedAttributeObject{
											Attributes: map[string]schema.Attribute{
												"key": schema.StringAttribute{
													Required: true,
												},
												"origin": schema.StringAttribute{
													Required: true,
												},
												"type": schema.StringAttribute{
													Required: true,
												},
												"filters": schema.ListNestedAttribute{
													Required: true,
													NestedObject: schema.NestedAttributeObject{
														Attributes: map[string]schema.Attribute{
															"op": schema.StringAttribute{
																Required: true,
															},
															"value": schema.StringAttribute{
																Required: true,
															},
														},
													},
												},
											},
										},
									},
								},
							},
						},
					},
					"revision_number": schema.Int64Attribute{
						Computed: true,
					},
					"read_only": schema.BoolAttribute{
						Computed: true,
					},
					"deprecated": schema.BoolAttribute{
						Computed: true,
					},
					"is_system_defined": schema.BoolAttribute{
						Computed: true,
					},
				},
			},
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				// Define types for v0 schema data_scope structure
				type v0SimpleModel struct {
					Operator   types.String `tfsdk:"operator"`
					Disabled   types.Bool   `tfsdk:"disabled"`
					Conditions types.List   `tfsdk:"conditions"`
				}
				type v0DataScopeModel struct {
					Simple types.Object `tfsdk:"simple"`
				}

				// Define a struct for v0 schema (without ID field)
				var priorStateData struct {
					UUID            types.String `tfsdk:"uuid"`
					Name            types.String `tfsdk:"name"`
					Role            types.Map    `tfsdk:"role"`
					Description     types.String `tfsdk:"description"`
					ClaimRole       types.String `tfsdk:"claim_role"`
					DataScope       types.Object `tfsdk:"data_scope"`
					RevisionNumber  types.Int64  `tfsdk:"revision_number"`
					ReadOnly        types.Bool   `tfsdk:"read_only"`
					Deprecated      types.Bool   `tfsdk:"deprecated"`
					IsSystemDefined types.Bool   `tfsdk:"is_system_defined"`
				}

				resp.Diagnostics.Append(req.State.Get(ctx, &priorStateData)...)
				if resp.Diagnostics.HasError() {
					return
				}

				// Transform the DataScope from v0 structure to v1 structure
				var upgradedDataScope types.Object
				if priorStateData.DataScope.IsNull() || priorStateData.DataScope.IsUnknown() {
					upgradedDataScope = types.ObjectNull(dataScopeAttrTypes())
				} else {
					// Parse the v0 data_scope
					var v0DataScope v0DataScopeModel
					resp.Diagnostics.Append(priorStateData.DataScope.As(ctx, &v0DataScope, basetypes.ObjectAsOptions{})...)
					if resp.Diagnostics.HasError() {
						return
					}

					// Build the new data_scope with proper types
					var simpleObj types.Object
					if v0DataScope.Simple.IsNull() || v0DataScope.Simple.IsUnknown() {
						simpleObj = types.ObjectNull(groupAttrTypes())
					} else {
						// Parse v0 simple
						var v0Simple v0SimpleModel
						resp.Diagnostics.Append(v0DataScope.Simple.As(ctx, &v0Simple, basetypes.ObjectAsOptions{})...)
						if resp.Diagnostics.HasError() {
							return
						}

						// Create the new simple object with disabled field (default to false if not set)
						disabled := v0Simple.Disabled
						if disabled.IsNull() || disabled.IsUnknown() {
							disabled = types.BoolValue(false)
						}

						simpleObjValue, diags := types.ObjectValue(groupAttrTypes(), map[string]attr.Value{
							"operator":   v0Simple.Operator,
							"disabled":   disabled,
							"conditions": v0Simple.Conditions,
						})
						resp.Diagnostics.Append(diags...)
						if resp.Diagnostics.HasError() {
							return
						}
						simpleObj = simpleObjValue
					}

					// Create the new data_scope with both simple and advanced (advanced is null for v0 upgrades)
					dataScopeObjValue, diags := types.ObjectValue(dataScopeAttrTypes(), map[string]attr.Value{
						"simple":   simpleObj,
						"advanced": types.ObjectNull(advancedDataScopeAttrTypes()),
					})
					resp.Diagnostics.Append(diags...)
					if resp.Diagnostics.HasError() {
						return
					}
					upgradedDataScope = dataScopeObjValue
				}

				// Initialize the upgraded state data
				upgradedStateData := policyResourceModel{
					ID:                 priorStateData.UUID, // Set ID from UUID - this is the key migration
					UUID:               priorStateData.UUID,
					Name:               priorStateData.Name,
					Role:               priorStateData.Role,
					FeaturePermissions: types.MapNull(types.StringType),
					Description:        priorStateData.Description,
					ClaimRole:          priorStateData.ClaimRole,
					DataScope:          upgradedDataScope,
					RevisionNumber:     priorStateData.RevisionNumber,
					ReadOnly:           priorStateData.ReadOnly,
					Deprecated:         priorStateData.Deprecated,
					IsSystemDefined:    priorStateData.IsSystemDefined,
				}

				resp.Diagnostics.Append(resp.State.Set(ctx, upgradedStateData)...)
			},
		},
	}
}

// Helper functions to define attribute types for state upgrade
func filtersAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"op":    types.StringType,
		"value": types.StringType,
	}
}

func conditionAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"key":    types.StringType,
		"origin": types.StringType,
		"type":   types.StringType,
		"filters": types.ListType{
			ElemType: types.ObjectType{AttrTypes: filtersAttrTypes()},
		},
	}
}

func groupAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"operator": types.StringType,
		"disabled": types.BoolType,
		"conditions": types.ListType{
			ElemType: types.ObjectType{AttrTypes: conditionAttrTypes()},
		},
	}
}

func advancedDataScopeAttrTypes() map[string]attr.Type {
	groupType := types.ObjectType{AttrTypes: groupAttrTypes()}
	return map[string]attr.Type{
		"cloud_cost": groupType,
		"dbm":        groupType,
		"events":     groupType,
		"logs":       groupType,
		"metrics":    groupType,
		"monitors":   groupType,
		"rum":        groupType,
		"traces":     groupType,
		"workloads":  groupType,
	}
}

func dataScopeAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"simple":   types.ObjectType{AttrTypes: groupAttrTypes()},
		"advanced": types.ObjectType{AttrTypes: advancedDataScopeAttrTypes()},
	}
}

// Temporarily remove ImportState until fully implemented.
func (r *policyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
