package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                   = &ingestionKeyResource{}
	_ resource.ResourceWithConfigure      = &ingestionKeyResource{}
	_ resource.ResourceWithImportState    = &ingestionKeyResource{}
	_ resource.ResourceWithValidateConfig = &ingestionKeyResource{}
)

// The API refuses a scope longer than this, and "*", which no key may name.
const ingestionKeyScopeMaxLength = 253

func NewIngestionKeyResource() resource.Resource {
	return &ingestionKeyResource{}
}

type ingestionKeyResource struct {
	client ApiClient
}

type ingestionKeyResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Name         types.String `tfsdk:"name"`
	CreatedBy    types.String `tfsdk:"created_by"`
	CreationDate types.String `tfsdk:"creation_date"` // Deprecated: No longer provided by API v1.84.0+
	Key          types.String `tfsdk:"key"`
	Type         types.String `tfsdk:"type"`
	RemoteConfig types.Bool   `tfsdk:"remote_config"`
	Cluster      types.String `tfsdk:"cluster"`
	Env          types.String `tfsdk:"env"`
	Tags         types.List   `tfsdk:"tags"`
}

func (r *ingestionKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ingestionkey"
}

func (r *ingestionKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Ingestion Key resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the ingestion key.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the ingestion key.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"created_by": schema.StringAttribute{
				Description: "The user who created the ingestion key.",
				Computed:    true,
			},
			"creation_date": schema.StringAttribute{
				Description:        "The creation date of the ingestion key. Deprecated: No longer provided by API v1.84.0+",
				Computed:           true,
				DeprecationMessage: "This field is no longer populated by the Groundcover API as of SDK v1.84.0",
			},
			"key": schema.StringAttribute{
				Description: "The actual key value for ingestion.",
				Computed:    true,
			},
			"type": schema.StringAttribute{
				Description: "The type of the ingestion key. Valid values are: 'sensor', 'rum', 'thirdParty'.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"remote_config": schema.BoolAttribute{
				Description: "Indicates if the ingestion key is configured for remote configuration.",
				Optional:    true,
				Computed:    true,
			},
			"cluster": schema.StringAttribute{
				Description: "Limits the key's remote configuration to this cluster, as the sensor reports its name. " +
					"A client that uses the key for another cluster is refused. Omit to allow every cluster. " +
					"Requires remote configuration. Changing it replaces the key, so the key gets a new value.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, ingestionKeyScopeMaxLength),
					stringvalidator.NoneOf("*"),
				},
			},
			"env": schema.StringAttribute{
				Description: "Limits the key's remote configuration to this env, as the sensor reports its name. " +
					"An empty string limits it to clusters installed without an env. Omit to allow every env. " +
					"Requires remote configuration. Changing it replaces the key, so the key gets a new value.",
				Optional: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtMost(ingestionKeyScopeMaxLength),
					stringvalidator.NoneOf("*"),
				},
			},
			"tags": schema.ListAttribute{
				Description: "Tags associated with the ingestion key.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *ingestionKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
}

// Create creates the resource and sets the initial Terraform state.
func (r *ingestionKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ingestionKeyResourceModel
	diags := req.Plan.Get(ctx, &plan)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("Creating Ingestion key: %s", plan.Name.ValueString()))
	tags, diags := r.tagsFromList(ctx, plan.Tags)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	nameStr := plan.Name.ValueString()
	typeStr := plan.Type.ValueString()
	var remoteConfig *bool
	if !plan.RemoteConfig.IsNull() && !plan.RemoteConfig.IsUnknown() {
		val := plan.RemoteConfig.ValueBool()
		remoteConfig = &val
	}

	createReq := &models.CreateIngestionKeyRequest{
		Name:         &nameStr,
		Type:         &typeStr,
		RemoteConfig: remoteConfig,
		Cluster:      plan.Cluster.ValueString(),
		Env:          plan.Env.ValueStringPointer(),
		Tags:         tags,
	}

	tflog.Debug(ctx, "Sending CreateIngestionKeyRequest to SDK", map[string]any{"name": nameStr, "type": typeStr, "remote_config": remoteConfig, "tags": tags})
	result, err := r.client.CreateIngestionKey(ctx, createReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Ingestion Key",
			fmt.Sprintf("Could not create Ingestion Key: %s", err.Error()),
		)
		return
	}

	resp.Diagnostics.Append(r.verifyCreatedScope(ctx, plan, result)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Map response back to state
	state := ingestionKeyResourceModel{
		ID:           types.StringValue(result.Name), // Use name as ID for ingestion keys
		Name:         types.StringValue(result.Name),
		CreatedBy:    types.StringValue(result.CreatedBy),
		CreationDate: types.StringNull(), // No longer provided by API
		Key:          types.StringValue(result.Key),
		Type:         types.StringValue(result.Type),
		RemoteConfig: types.BoolValue(result.RemoteConfig), // API always returns a bool
		Cluster:      clusterToState(result.Cluster),
		Env:          types.StringPointerValue(result.Env),
	}

	state.Tags, diags = r.tagsToList(ctx, result.Tags)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *ingestionKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ingestionKeyResourceModel
	diags := req.State.Get(ctx, &state)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("Reading Ingestion Key resource: %s", state.Name.ValueString()))

	// Retry logic to handle timing issues - match SDK e2e pattern exactly
	targetName := state.Name.ValueString()

	// Retry logic for API consistency - use 10 seconds like SDK e2e pattern
	timeout := time.Now().Add(10 * time.Second)
	var response []*models.IngestionKeyResult

	for {
		// List ingestion keys by name like the SDK e2e test
		listResp, err := r.client.ListIngestionKeys(ctx, &models.ListIngestionKeysRequest{
			Name: targetName,
		})

		if err != nil {
			resp.Diagnostics.AddError(
				"Error Reading Ingestion Key",
				fmt.Sprintf("Could not read Ingestion Key: %s", err.Error()),
			)
			return
		}

		if len(listResp) > 0 || time.Now().After(timeout) {
			response = listResp
			break
		}

		tflog.Debug(ctx, fmt.Sprintf("Waiting for Ingestion Key %s to be listed, retrying...", targetName))
		time.Sleep(1 * time.Second)
	}

	if len(response) == 0 {
		tflog.Warn(ctx, fmt.Sprintf("Ingestion Key not found after timeout: %s", state.Name.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}

	tflog.Debug(ctx, fmt.Sprintf("Ingestion Key found: %s", state.Name.ValueString()))

	// Update state with the first found key
	ingestionKey := response[0]
	state.ID = types.StringValue(ingestionKey.Name) // Ensure ID is set
	state.CreatedBy = types.StringValue(ingestionKey.CreatedBy)
	// state.CreationDate - preserve existing value since API no longer provides it
	state.Key = types.StringValue(ingestionKey.Key)
	state.Type = types.StringValue(ingestionKey.Type)
	state.RemoteConfig = types.BoolValue(ingestionKey.RemoteConfig)
	state.Cluster = clusterToState(ingestionKey.Cluster)
	state.Env = types.StringPointerValue(ingestionKey.Env)
	state.Tags, diags = r.tagsToList(ctx, ingestionKey.Tags)
	if diags.HasError() {
		resp.Diagnostics.Append(diags...)
		return
	}

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *ingestionKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Ingestion keys are immutable in this implementation.
	tflog.Warn(ctx, "Update operation is not supported for Ingestion Key resource. Please use Create or Delete operations instead.")
}

func (r *ingestionKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ingestionKeyResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ingestionKeyName := state.Name.ValueString()
	tflog.Debug(ctx, fmt.Sprintf("Deleting Ingestion Key resource: %s", ingestionKeyName))

	deleteReq := &models.DeleteIngestionKeyRequest{
		Name: &ingestionKeyName,
	}
	if err := r.client.DeleteIngestionKey(ctx, deleteReq); err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting Ingestion Key",
			fmt.Sprintf("Could not delete Ingestion Key: %s", err.Error()),
		)
		return
	}

	// Remove the resource from state
	resp.State.RemoveResource(ctx)
	tflog.Debug(ctx, fmt.Sprintf("Removed Ingestion Key resource from state: %s", ingestionKeyName))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		tflog.Error(ctx, "Error removing Ingestion Key resource from state", map[string]any{"name": ingestionKeyName})
		return
	}
	tflog.Debug(ctx, fmt.Sprintf("Successfully deleted Ingestion Key resource: %s", ingestionKeyName))
}

// ImportState imports the resource from its ID.
func (r *ingestionKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("name"), req, resp)
}

// ValidateConfig refuses a scope on a key without remote configuration, which the API answers with 400.
func (r *ingestionKeyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config ingestionKeyResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var scoped path.Path
	switch {
	case !config.Cluster.IsNull() && !config.Cluster.IsUnknown():
		scoped = path.Root("cluster")
	case !config.Env.IsNull() && !config.Env.IsUnknown():
		scoped = path.Root("env")
	default:
		return
	}

	// Without remote_config, the API decides by type: only sensor keys get remote configuration.
	var remoteConfig bool
	switch {
	case config.RemoteConfig.IsUnknown():
		return
	case !config.RemoteConfig.IsNull():
		remoteConfig = config.RemoteConfig.ValueBool()
	case config.Type.IsUnknown():
		return
	default:
		remoteConfig = config.Type.ValueString() == "sensor"
	}

	if !remoteConfig {
		resp.Diagnostics.AddAttributeError(
			scoped,
			"Scope requires remote configuration",
			"cluster and env limit the key's remote configuration, which this key doesn't have. "+
				"Set remote_config = true, or remove cluster and env.",
		)
	}
}

// verifyCreatedScope fails when the backend created the key without the scope that was asked for, which a backend
// that predates scoped keys does silently. It deletes the key, since a broader key than asked for must not stay usable.
func (r *ingestionKeyResource) verifyCreatedScope(ctx context.Context, plan ingestionKeyResourceModel, result *models.IngestionKeyResult) diag.Diagnostics {
	var diags diag.Diagnostics

	cluster, env := clusterToState(result.Cluster), types.StringPointerValue(result.Env)
	if cluster.Equal(plan.Cluster) && env.Equal(plan.Env) {
		return diags
	}

	name := plan.Name.ValueString()
	summary := "Ingestion Key Created Without Its Scope"
	detail := fmt.Sprintf("Asked for cluster %s and env %s, but the backend created the key with cluster %s and env %s. "+
		"The backend may not support scoped ingestion keys yet.", scopeString(plan.Cluster), scopeString(plan.Env),
		scopeString(cluster), scopeString(env))

	if err := r.client.DeleteIngestionKey(ctx, &models.DeleteIngestionKeyRequest{Name: &name}); err != nil {
		diags.AddError(summary, fmt.Sprintf("%s Deleting the key %q also failed, so delete it by hand: %s", detail, name, err.Error()))
		return diags
	}

	diags.AddError(summary, detail+" The key was deleted.")
	return diags
}

// clusterToState maps the API's cluster to state. The API omits it for a key that allows every cluster, and never
// returns an empty cluster, so "" means none.
func clusterToState(cluster string) types.String {
	if cluster == "" {
		return types.StringNull()
	}
	return types.StringValue(cluster)
}

// scopeString shows a scope value in an error, telling an omitted one apart from an empty one.
func scopeString(value types.String) string {
	if value.IsNull() {
		return "(any)"
	}
	return fmt.Sprintf("%q", value.ValueString())
}

func (r *ingestionKeyResource) tagsFromList(ctx context.Context, listVal types.List) ([]string, diag.Diagnostics) {
	var diags diag.Diagnostics

	if listVal.IsNull() || listVal.IsUnknown() {
		return nil, diags
	}

	var tags []string
	diags = listVal.ElementsAs(ctx, &tags, false)
	return tags, diags
}

func (r *ingestionKeyResource) tagsToList(ctx context.Context, tags []string) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	if tags == nil {
		return types.ListNull(types.StringType), diags
	}

	if len(tags) == 0 {
		return types.ListValueMust(types.StringType, []attr.Value{}), diags
	}

	elements := make([]attr.Value, len(tags))
	for i, tag := range tags {
		elements[i] = types.StringValue(tag)
	}

	listVal, diagsNew := types.ListValue(types.StringType, elements)
	diags.Append(diagsNew...)
	return listVal, diags
}
