// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/go-openapi/strfmt"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func logsQuotaSettingsTestState(t *testing.T, model logsQuotaSettingsResourceModel) tfsdk.State {
	t.Helper()
	schemaResp := &fwresource.SchemaResponse{}
	(&logsQuotaSettingsResource{}).Schema(context.Background(), fwresource.SchemaRequest{}, schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(context.Background(), &model); diags.HasError() {
		t.Fatalf("failed to build state: %v", diags)
	}
	return state
}

func logsQuotaSettingsTestPlan(interval string) logsQuotaSettingsResourceModel {
	return logsQuotaSettingsResourceModel{
		ID:            types.StringValue(logsQuotaSettingsID),
		Interval:      types.StringValue(interval),
		IsProvisioned: types.BoolValue(true),
		UpdatedBy:     types.StringUnknown(),
		UpdatedAt:     types.StringUnknown(),
	}
}

func TestLogsQuotaSettingsCreateAdoptsTheSettingsWithAPut(t *testing.T) {
	mock := &logsQuotaMockClient{settingsWarn: "the current counts carry over"}
	plan := logsQuotaSettingsTestPlan("day")

	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: logsQuotaSettingsTestState(t, plan).Schema}}
	(&logsQuotaSettingsResource{client: mock}).Create(context.Background(),
		fwresource.CreateRequest{Plan: tfsdk.Plan(logsQuotaSettingsTestState(t, plan))}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if req := mock.settingsReq; req == nil || *req.Interval != "day" || req.IsProvisioned == nil || !*req.IsProvisioned {
		t.Fatalf("PUT = %+v, want interval day and isProvisioned true", req)
	}
	warned := false
	for _, w := range resp.Diagnostics.Warnings() {
		warned = warned || (w.Summary() == logsQuotaSettingsChangeWarningSummary && w.Detail() == "the current counts carry over")
	}
	if !warned {
		t.Fatalf("the API's interval change warning must be surfaced, got %v", resp.Diagnostics)
	}
	var state logsQuotaSettingsResourceModel
	resp.Diagnostics.Append(resp.State.Get(context.Background(), &state)...)
	if state.ID.ValueString() != "logs" || state.Interval.ValueString() != "day" || !state.IsProvisioned.ValueBool() ||
		state.UpdatedBy.ValueString() != "terraform@example.com" || state.UpdatedAt.ValueString() == "" {
		t.Fatalf("state not mapped from the response: %+v", state)
	}
}

func TestLogsQuotaSettingsReadRefreshesFromTheAPI(t *testing.T) {
	mock := &logsQuotaMockClient{settings: &models.IngestionQuotaSettings{
		Signal: "logs", Interval: "hour", IsProvisioned: false, UpdatedBy: "user@example.com",
		UpdatedAt: strfmt.DateTime(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)),
	}}
	prior := logsQuotaSettingsTestState(t, logsQuotaSettingsResourceModel{
		ID: types.StringValue("logs"), Interval: types.StringValue("day"), IsProvisioned: types.BoolValue(true),
		UpdatedBy: types.StringValue("terraform@example.com"), UpdatedAt: types.StringValue("then"),
	})
	resp := &fwresource.ReadResponse{State: prior}
	(&logsQuotaSettingsResource{client: mock}).Read(context.Background(), fwresource.ReadRequest{State: prior}, resp)

	var state logsQuotaSettingsResourceModel
	resp.Diagnostics.Append(resp.State.Get(context.Background(), &state)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if state.Interval.ValueString() != "hour" || state.IsProvisioned.ValueBool() || state.UpdatedBy.ValueString() != "user@example.com" {
		t.Fatalf("state must reflect the API, got %+v", state)
	}
}

func TestLogsQuotaSettingsDestroyForgetsWithoutCallingTheAPI(t *testing.T) {
	r := &logsQuotaSettingsResource{client: &logsQuotaMockClient{}}

	deleteResp := &fwresource.DeleteResponse{}
	r.Delete(context.Background(), fwresource.DeleteRequest{}, deleteResp)

	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(context.Background(), fwresource.SchemaRequest{}, schemaResp)
	planResp := &fwresource.ModifyPlanResponse{}
	r.ModifyPlan(context.Background(), fwresource.ModifyPlanRequest{
		Plan: tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(context.Background()), nil)},
	}, planResp)

	for name, diags := range map[string]int{"delete": len(deleteResp.Diagnostics.Warnings()), "plan": len(planResp.Diagnostics.Warnings())} {
		if diags != 1 {
			t.Errorf("%s: %d warnings, want 1", name, diags)
		}
	}
	if deleteResp.Diagnostics.HasError() || planResp.Diagnostics.HasError() {
		t.Fatalf("destroy must not fail: %v %v", deleteResp.Diagnostics, planResp.Diagnostics)
	}
}

func TestLogsQuotaSettingsImportOnlyAcceptsTheLogsSignal(t *testing.T) {
	for id, wantErr := range map[string]bool{"logs": false, "traces": true} {
		t.Run(id, func(t *testing.T) {
			state := logsQuotaSettingsTestState(t, logsQuotaSettingsResourceModel{
				ID: types.StringNull(), Interval: types.StringNull(), IsProvisioned: types.BoolNull(),
				UpdatedBy: types.StringNull(), UpdatedAt: types.StringNull(),
			})
			resp := &fwresource.ImportStateResponse{State: state}
			(&logsQuotaSettingsResource{}).ImportState(context.Background(), fwresource.ImportStateRequest{ID: id}, resp)
			if resp.Diagnostics.HasError() != wantErr {
				t.Fatalf("HasError() = %v, want %v (%v)", resp.Diagnostics.HasError(), wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestAccLogsQuotaSettingsResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckLogsQuotaSettingsKept("hour"),
		Steps: []resource.TestStep{
			{
				Config: testAccLogsQuotaSettingsConfig("day"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_logs_quota_settings.logs", "id", "logs"),
					resource.TestCheckResourceAttr("groundcover_logs_quota_settings.logs", "interval", "day"),
					resource.TestCheckResourceAttr("groundcover_logs_quota_settings.logs", "is_provisioned", "true"),
					resource.TestCheckResourceAttrSet("groundcover_logs_quota_settings.logs", "updated_at"),
				),
			},
			{ResourceName: "groundcover_logs_quota_settings.logs", ImportState: true, ImportStateId: "logs", ImportStateVerify: true},
			{
				Config: testAccLogsQuotaSettingsConfig("hour"),
				Check:  resource.TestCheckResourceAttr("groundcover_logs_quota_settings.logs", "interval", "hour"),
			},
			{Config: testAccLogsQuotaSettingsConfig("hour"), PlanOnly: true},
		},
	})
}

func testAccLogsQuotaSettingsConfig(interval string) string {
	return fmt.Sprintf(`
resource "groundcover_logs_quota_settings" "logs" {
  interval = %q
}
`, interval)
}

func testAccCheckLogsQuotaSettingsKept(interval string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		client, err := testAccLogsQuotaClient()
		if err != nil {
			return fmt.Errorf("failed to create client: %w", err)
		}
		settings, err := client.GetLogsQuotaSettings(context.Background())
		if err != nil {
			return err
		}
		if settings.Interval != interval {
			return fmt.Errorf("interval = %q after destroy, want it kept at %q", settings.Interval, interval)
		}
		return nil
	}
}
