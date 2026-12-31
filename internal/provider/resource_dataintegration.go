package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure resource implements required interfaces
var (
	_ resource.Resource                   = &dataIntegrationResource{}
	_ resource.ResourceWithConfigure      = &dataIntegrationResource{}
	_ resource.ResourceWithImportState    = &dataIntegrationResource{}
	_ resource.ResourceWithValidateConfig = &dataIntegrationResource{}
)

const (
	secretRefPrefix = "secretRef::"
	// linkedSecretRefPrefix starts the reference that the API returns in place of a credential that was sent to it.
	linkedSecretRefPrefix = secretRefPrefix + "store::linked-"

	// credentialPathsKey is the private state key of the paths in `credentials`. An API that doesn't replace a credential
	// with a reference returns its value, and Read must not write that to the state.
	credentialPathsKey = "credential_paths"
)

func NewDataIntegrationResource() resource.Resource {
	return &dataIntegrationResource{}
}

type dataIntegrationResource struct {
	client ApiClient
}

type dataIntegrationResourceModel struct {
	ID                 types.String `tfsdk:"id"`
	Type               types.String `tfsdk:"type"`
	Cluster            types.String `tfsdk:"cluster"`
	Config             types.String `tfsdk:"config"`
	Credentials        types.Map    `tfsdk:"credentials"`
	CredentialsVersion types.Int64  `tfsdk:"credentials_version"`
	IsPaused           types.Bool   `tfsdk:"is_paused"`
	UpdatedAt          types.String `tfsdk:"updated_at"`
	UpdatedBy          types.String `tfsdk:"updated_by"`
}

func (r *dataIntegrationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dataintegration"
}

func (r *dataIntegrationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "DataIntegration resource for managing groundcover's integrations with external services such as cloud providers, databases and more. This resource is composed of general metadata on the integration and a specific configuration per data source. Navigate to the relevant nested schema according to your specific needs.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the data integration configuration.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"type": schema.StringAttribute{
				Description: "The type of data integration, for example `aws`, `cloudwatch`, `gcpmetrics`, `azuremetrics`, `prometheusscrape`, `clickhousedbm` or `postgresqldbm`. See the supported types table in the documentation. Changing this forces a new integration to be created, which assigns a new `id`.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"cluster": schema.StringAttribute{
				Description: "The groundcover cluster that runs the data integration. If unspecified, it runs in the groundcover backend. Set it to run the integration from the cluster-level integrations agent instead - required when `config` uses a `secretRef::k8s::<namespace>::<secret-name>::<key>` reference, since only the agent can read Kubernetes secrets. Changing this forces a new integration to be created, which assigns a new `id`.",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"config": schema.StringAttribute{
				Description: "The JSON configuration for the data integration, as a string - build it with `jsonencode`. Its structure depends on `type` and is validated by the API on create and update, so an invalid configuration surfaces as an apply error. It is stored in Terraform state as plain text, so set passwords, tokens and keys in `credentials` instead.",
				Required:    true,
			},
			"credentials": schema.MapAttribute{
				Description: "The passwords, tokens and keys of the data integration, which the provider adds to `config`. Each key is the path of the value in `config`, for example `authentication.basicAuth.password`, and `config` must not set it too. Write-only: the values are never stored in Terraform state or plan, so also change `credentials_version` when a value changes. Requires Terraform 1.11 or later. Can't be used with `cluster`.",
				ElementType: types.StringType,
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
				Validators:  []validator.Map{mapvalidator.ConflictsWith(path.MatchRoot("cluster"))},
			},
			"credentials_version": schema.Int64Attribute{
				Description: "Change this number to send new values of `credentials`. Terraform can't see that a write-only value changed.",
				Optional:    true,
			},
			"is_paused": schema.BoolAttribute{
				Description: "Whether the data integration is paused. Default: `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"updated_at": schema.StringAttribute{
				Description: "The last update timestamp of the data integration configuration.",
				Computed:    true,
			},
			"updated_by": schema.StringAttribute{
				Description: "The user who last updated the data integration configuration.",
				Computed:    true,
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *dataIntegrationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ValidateConfig reports a credential that has no place in config while planning.
func (r *dataIntegrationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config dataIntegrationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.Config.IsUnknown() {
		return
	}

	credentials := map[string]string{}
	for credentialPath := range config.Credentials.Elements() {
		credentials[credentialPath] = ""
	}
	if _, err := addCredentials(config.Config.ValueString(), credentials); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("credentials"), "Invalid credentials", err.Error())
	}
}

// configToSend returns the planned config with the credentials in it, and what to remember under credentialPathsKey.
// config is the request's: a write-only value is not in the plan.
func (m dataIntegrationResourceModel) configToSend(ctx context.Context, config tfsdk.Config) (string, []byte, diag.Diagnostics) {
	var credentials map[string]string
	diags := config.GetAttribute(ctx, path.Root("credentials"), &credentials)
	if diags.HasError() || len(credentials) == 0 {
		return m.Config.ValueString(), nil, diags
	}

	toSend, err := addCredentials(m.Config.ValueString(), credentials)
	if err != nil {
		diags.AddAttributeError(path.Root("credentials"), "Invalid credentials", err.Error())
		return "", nil, diags
	}
	paths, err := json.Marshal(slices.Sorted(maps.Keys(credentials)))
	if err != nil {
		diags.AddError("Error Saving Credential Paths", err.Error())
	}
	return toSend, paths, diags
}

// Create creates the resource and sets the initial Terraform state.
func (r *dataIntegrationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Read Terraform plan data into the model
	var plan dataIntegrationResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating DataIntegration", map[string]any{"type": plan.Type.ValueString()})

	config, credentialPaths, diags := plan.configToSend(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create request model
	createReq := &models.CreateDataIntegrationConfigRequest{
		Config:   config,
		IsPaused: plan.IsPaused.ValueBool(),
	}

	// Set pointer fields only if they are not null
	if !plan.Cluster.IsNull() {
		cluster := plan.Cluster.ValueString()
		createReq.Cluster = &cluster
	}

	// Call API client to create the data integration
	createdConfig, err := r.client.CreateDataIntegration(ctx, plan.Type.ValueString(), createReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating DataIntegration",
			fmt.Sprintf("Could not create DataIntegration: %s", err.Error()),
		)
		return
	}

	// Map response back to plan
	plan.ID = types.StringValue(createdConfig.ID)
	// Handle nullable fields using StringPointerValue
	plan.Cluster = types.StringPointerValue(createdConfig.Cluster)
	// plan.Config stays as it was written. The API can return a reference in place of a credential, and Terraform fails
	// when an apply changes a planned value.
	plan.UpdatedAt = types.StringValue(createdConfig.UpdateTimestamp.String())
	plan.UpdatedBy = types.StringValue(createdConfig.UpdatedBy)
	plan.IsPaused = types.BoolValue(createdConfig.IsPaused)

	tflog.Debug(ctx, fmt.Sprintf("DataIntegration created with ID: %s", createdConfig.ID))

	// Set state to fully populated model
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, credentialPathsKey, credentialPaths)...)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, fmt.Sprintf("Successfully created and populated DataIntegration resource with ID %s", createdConfig.ID))
}

// Read refreshes the Terraform state with the latest data.
func (r *dataIntegrationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state dataIntegrationResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Reading DataIntegration resource", map[string]any{"id": state.ID.ValueString(), "type": state.Type.ValueString()})

	// Call API client to get the data integration
	configEntry, err := r.client.GetDataIntegration(ctx, state.Type.ValueString(), state.ID.ValueString())
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			tflog.Warn(ctx, "DataIntegration not found, removing from state")
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading DataIntegration",
			fmt.Sprintf("Could not read DataIntegration: %s", err.Error()),
		)
		return
	}

	// Handle case where data integration was deleted
	if configEntry == nil {
		tflog.Warn(ctx, "DataIntegration not found, removing from state")
		resp.State.RemoveResource(ctx)
		return
	}

	var credentialPaths []string
	if stored, diags := req.Private.GetKey(ctx, credentialPathsKey); stored != nil {
		if err := json.Unmarshal(stored, &credentialPaths); err != nil {
			diags.AddError("Error Reading Credential Paths", err.Error())
		}
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Update state
	state.ID = types.StringValue(configEntry.ID)
	state.Type = types.StringValue(configEntry.Type)
	// Handle nullable fields using StringPointerValue
	state.Cluster = types.StringPointerValue(configEntry.Cluster)
	state.Config = types.StringValue(hideCredentials(configEntry.Config, state.Config.ValueString(), credentialPaths))
	state.IsPaused = types.BoolValue(configEntry.IsPaused)
	state.UpdatedAt = types.StringValue(configEntry.UpdateTimestamp.String())
	state.UpdatedBy = types.StringValue(configEntry.UpdatedBy)

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, fmt.Sprintf("Successfully read DataIntegration resource with ID %s", configEntry.ID))
}

// Update updates the resource and sets the updated Terraform state.
func (r *dataIntegrationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Read Terraform plan data into the model
	var plan dataIntegrationResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Updating DataIntegration", map[string]any{"id": plan.ID.ValueString(), "type": plan.Type.ValueString()})

	config, credentialPaths, diags := plan.configToSend(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create update request model
	updateReq := &models.CreateDataIntegrationConfigRequest{
		Config:   config,
		IsPaused: plan.IsPaused.ValueBool(),
	}

	// Set pointer fields only if they are not null
	if !plan.Cluster.IsNull() {
		cluster := plan.Cluster.ValueString()
		updateReq.Cluster = &cluster
	}

	// Call API client to update the data integration
	updatedConfig, err := r.client.UpdateDataIntegration(ctx, plan.Type.ValueString(), plan.ID.ValueString(), updateReq)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating DataIntegration",
			fmt.Sprintf("Could not update DataIntegration: %s", err.Error()),
		)
		return
	}

	// Update state
	// Handle nullable fields using StringPointerValue
	plan.Cluster = types.StringPointerValue(updatedConfig.Cluster)
	// plan.Config stays as it was written, as in Create.
	plan.IsPaused = types.BoolValue(updatedConfig.IsPaused)
	plan.UpdatedAt = types.StringValue(updatedConfig.UpdateTimestamp.String())
	plan.UpdatedBy = types.StringValue(updatedConfig.UpdatedBy)

	// Set refreshed state
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, credentialPathsKey, credentialPaths)...)
	diags = resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Debug(ctx, fmt.Sprintf("Successfully updated DataIntegration resource with ID %s", updatedConfig.ID))
}

// Delete deletes the resource from Terraform state.
func (r *dataIntegrationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Read Terraform prior state data into the model
	var state dataIntegrationResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting DataIntegration resource", map[string]any{"id": state.ID.ValueString(), "type": state.Type.ValueString()})

	// Call API client to delete the data integration
	var cluster *string
	if !state.Cluster.IsNull() {
		clusterVal := state.Cluster.ValueString()
		cluster = &clusterVal
	}

	err := r.client.DeleteDataIntegration(ctx, state.Type.ValueString(), state.ID.ValueString(), cluster)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			tflog.Warn(ctx, "DataIntegration not found during delete, treating as successful (idempotent delete)")
		} else {
			resp.Diagnostics.AddError(
				"Error Deleting DataIntegration",
				fmt.Sprintf("Could not delete DataIntegration: %s", err.Error()),
			)
			return
		}
	}

	tflog.Debug(ctx, fmt.Sprintf("Successfully deleted DataIntegration resource with ID %s", state.ID.ValueString()))
}

// ImportState imports an existing resource into Terraform state.
func (r *dataIntegrationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import format: "type:id" (e.g., "cloudwatch:abc123")
	importParts := len(req.ID)
	if importParts == 0 {
		resp.Diagnostics.AddError(
			"Invalid Import Format",
			"Import ID must be in the format 'type:id' (e.g., 'cloudwatch:abc123')",
		)
		return
	}

	// Find the separator
	var separatorIndex = -1
	for i, char := range req.ID {
		if char == ':' {
			separatorIndex = i
			break
		}
	}

	if separatorIndex == -1 {
		resp.Diagnostics.AddError(
			"Invalid Import Format",
			"Import ID must be in the format 'type:id' (e.g., 'cloudwatch:abc123')",
		)
		return
	}

	integrationType := req.ID[:separatorIndex]
	integrationID := req.ID[separatorIndex+1:]

	if integrationType == "" || integrationID == "" {
		resp.Diagnostics.AddError(
			"Invalid Import Format",
			"Both type and id must be non-empty. Format: 'type:id' (e.g., 'cloudwatch:abc123')",
		)
		return
	}

	// Set the type and id attributes
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("type"), integrationType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), integrationID)...)
}

// addCredentials returns config with each credential set at its path.
func addCredentials(config string, credentials map[string]string) (string, error) {
	if len(credentials) == 0 {
		return config, nil
	}
	root, err := decodeConfig(config)
	if err != nil {
		return "", fmt.Errorf("`config` must be a JSON object to add credentials to it: %w", err)
	}
	for _, credentialPath := range slices.Sorted(maps.Keys(credentials)) {
		keys := strings.Split(credentialPath, ".")
		object, name := root, keys[len(keys)-1]
		for _, key := range keys[:len(keys)-1] {
			if _, ok := object[key]; !ok {
				object[key] = map[string]any{}
			}
			child, ok := object[key].(map[string]any)
			if !ok {
				return "", fmt.Errorf("can't add %q to `config`: %q is not an object there", credentialPath, key)
			}
			object = child
		}
		if _, ok := object[name]; ok {
			return "", fmt.Errorf("%q is set in both `config` and `credentials`: remove it from `config`", credentialPath)
		}
		object[name] = credentials[credentialPath]
	}
	encoded, err := json.Marshal(root)
	return string(encoded), err
}

// hideCredentials returns the config to keep in the state for the one that the API returned. It leaves out the values at
// credentialPaths, and a credential that was written in config itself stays as it was written. So only a change that was
// made outside of Terraform differs from written, the config in the state until now.
func hideCredentials(returned, written string, credentialPaths []string) string {
	returnedConfig, err := decodeConfig(returned)
	if err != nil {
		return returned
	}
	writtenConfig, err := decodeConfig(written)
	if err != nil {
		return returned // an import has no config yet
	}
	if !hideIn(returnedConfig, writtenConfig, "", credentialPaths) {
		return returned
	}
	if reflect.DeepEqual(returnedConfig, writtenConfig) {
		return written
	}
	encoded, err := json.Marshal(returnedConfig)
	if err != nil {
		return written
	}
	return string(encoded)
}

// hideIn does the work of hideCredentials for one object, and reports whether it changed returned.
func hideIn(returned, written map[string]any, prefix string, credentialPaths []string) bool {
	changed := false
	for key, value := range returned {
		writtenValue, isWritten := written[key]
		switch value := value.(type) {
		case map[string]any:
			writtenObject, _ := writtenValue.(map[string]any)
			if hideIn(value, writtenObject, prefix+key+".", credentialPaths) {
				changed = true
				if len(value) == 0 && !isWritten {
					delete(returned, key) // addCredentials added it
				}
			}
		case string:
			typed, _ := writtenValue.(string)
			switch {
			case slices.Contains(credentialPaths, prefix+key):
				delete(returned, key)
				changed = true
			case strings.HasPrefix(value, linkedSecretRefPrefix) && typed != "" && !strings.HasPrefix(typed, secretRefPrefix):
				returned[key] = typed
				changed = true
			}
		}
	}
	return changed
}

func decodeConfig(config string) (map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(config))
	decoder.UseNumber() // a large number must not change
	var decoded map[string]any
	if err := decoder.Decode(&decoded); err != nil {
		return nil, err
	}
	if decoded == nil {
		return nil, errors.New("it is null")
	}
	return decoded, nil
}
