package provider

import (
	"context"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

func monitorIsProvisionedAttribute() schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "Whether groundcover marks the monitor as managed by Terraform (shown with a Terraform icon and locked in the UI). Set by the provider on every create and update.",
		Computed:            true,
		PlanModifiers:       []planmodifier.Bool{planIsProvisionedTrue{}},
	}
}

// planIsProvisionedTrue plans `true` on create and over a stored `false`, so a monitor
// groundcover doesn't mark as Terraform-managed gets an in-place update that sets it.
type planIsProvisionedTrue struct{}

func (planIsProvisionedTrue) Description(context.Context) string {
	return "Plans true on create and when the stored value is false."
}

func (m planIsProvisionedTrue) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (planIsProvisionedTrue) PlanModifyBool(_ context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	if req.State.Raw.IsNull() || (!req.StateValue.IsNull() && !req.StateValue.ValueBool()) {
		resp.PlanValue = types.BoolValue(true)
		return
	}
	// A null state value (older provider, not refreshed) keeps the framework's plan: null on a
	// no-op, so `-refresh=false` shows no diff; unknown when something else changes, so the
	// apply's `true` is consistent with the plan.
	if !req.StateValue.IsNull() {
		resp.PlanValue = req.StateValue
	}
}

// refreshMonitorIsProvisioned reads the flag from the API. Backends without the details
// route return 404; the current value is kept then.
func refreshMonitorIsProvisioned(ctx context.Context, client ApiClient, id string, current types.Bool) (types.Bool, error) {
	isProvisioned, err := client.GetMonitorIsProvisioned(ctx, id)
	if errors.Is(err, ErrNotFound) {
		tflog.Debug(ctx, "Monitor details route not found, keeping is_provisioned", map[string]any{"id": id})
		return current, nil
	}
	if err != nil {
		return current, err
	}
	return types.BoolValue(isProvisioned), nil
}
