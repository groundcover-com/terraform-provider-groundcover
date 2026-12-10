// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/go-openapi/strfmt"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type logsQuotaMockClient struct {
	ApiClient
	quota          *models.IngestionQuota
	getErr         error
	createReq      *models.IngestionQuotaRequest
	updateID       string
	updateReq      *models.IngestionQuotaRequest
	deletedID      string
	getCalled      bool
	settings       *models.IngestionQuotaSettings
	settingsGetErr error
	settingsReq    *models.IngestionQuotaSettingsRequest
	settingsWarn   string
}

func (m *logsQuotaMockClient) CreateLogsQuota(_ context.Context, req *models.IngestionQuotaRequest) (*models.IngestionQuota, error) {
	m.createReq = req
	return m.quota, nil
}

func (m *logsQuotaMockClient) GetLogsQuota(_ context.Context, _ string) (*models.IngestionQuota, error) {
	m.getCalled = true
	return m.quota, m.getErr
}

func (m *logsQuotaMockClient) UpdateLogsQuota(_ context.Context, id string, req *models.IngestionQuotaRequest) (*models.IngestionQuota, error) {
	m.updateID, m.updateReq = id, req
	return m.quota, nil
}

func (m *logsQuotaMockClient) DeleteLogsQuota(_ context.Context, id string) error {
	m.deletedID = id
	return nil
}

func (m *logsQuotaMockClient) GetLogsQuotaSettings(_ context.Context) (*models.IngestionQuotaSettings, error) {
	return m.settings, m.settingsGetErr
}

func (m *logsQuotaMockClient) UpdateLogsQuotaSettings(_ context.Context, req *models.IngestionQuotaSettingsRequest) (*models.IngestionQuotaSettingsUpdated, error) {
	m.settingsReq = req
	return &models.IngestionQuotaSettingsUpdated{
		Signal: "logs", Interval: *req.Interval, IsProvisioned: *req.IsProvisioned,
		UpdatedBy: "terraform@example.com", UpdatedAt: strfmt.DateTime(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)),
		Warning: m.settingsWarn,
	}, nil
}

func logsQuotaTestSchemaState(t *testing.T, model logsQuotaResourceModel) tfsdk.State {
	t.Helper()
	schemaResp := &fwresource.SchemaResponse{}
	(&logsQuotaResource{}).Schema(context.Background(), fwresource.SchemaRequest{}, schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(context.Background(), &model); diags.HasError() {
		t.Fatalf("failed to build state: %v", diags)
	}
	return state
}

func logsQuotaTestStateModel(t *testing.T, state tfsdk.State) logsQuotaResourceModel {
	t.Helper()
	var model logsQuotaResourceModel
	if diags := state.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("failed to read state: %v", diags)
	}
	return model
}

func logsQuotaTestPlan(groupBy ...string) logsQuotaResourceModel {
	return logsQuotaResourceModel{
		ID:            types.StringUnknown(),
		Name:          types.StringValue("checkout logs"),
		Description:   types.StringValue(""),
		Enabled:       types.BoolValue(true),
		Query:         types.StringValue(`workload:"checkout"`),
		Unit:          types.StringValue("count"),
		Limit:         types.Int64Value(1000),
		GroupBy:       types.SetValueMust(types.StringType, stringValues(groupBy)),
		SettingsID:    types.StringValue("logs"),
		IsProvisioned: types.BoolValue(true),
		CreatedBy:     types.StringUnknown(),
		CreatedAt:     types.StringUnknown(),
		UpdatedBy:     types.StringUnknown(),
		UpdatedAt:     types.StringUnknown(),
	}
}

func stringValues(values []string) []attr.Value {
	out := make([]attr.Value, 0, len(values))
	for _, v := range values {
		out = append(out, types.StringValue(v))
	}
	return out
}

func logsQuotaTestAPIQuota(notifications *models.IngestionQuotaNotifications) *models.IngestionQuota {
	at := strfmt.DateTime(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	return &models.IngestionQuota{
		ID: "quota-1", Name: "checkout logs", Signal: "logs", Enabled: true, Query: `workload:"checkout"`,
		Unit: "count", Limit: 1000, GroupBy: []string{"namespace", "workload"}, Notifications: notifications, IsProvisioned: true,
		CreatedBy: "terraform@example.com", CreatedAt: at, UpdatedBy: "terraform@example.com", UpdatedAt: at,
	}
}

func logsQuotaDefaultAPINotifications() *models.IngestionQuotaNotifications {
	return &models.IngestionQuotaNotifications{WarningEnabled: true, WarningPercent: 70, BlockEnabled: true, Method: "noNotifications", ConnectedApps: []string{}}
}

func TestLogsQuotaCreateWithoutNotificationsSendsEveryFieldWithDefaults(t *testing.T) {
	mock := &logsQuotaMockClient{quota: logsQuotaTestAPIQuota(logsQuotaDefaultAPINotifications())}
	plan := logsQuotaTestPlan("workload", "namespace")

	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: logsQuotaTestSchemaState(t, plan).Schema}}
	(&logsQuotaResource{client: mock}).Create(context.Background(),
		fwresource.CreateRequest{Plan: tfsdk.Plan(logsQuotaTestSchemaState(t, plan))}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	req := mock.createReq
	if req.IsProvisioned == nil || !*req.IsProvisioned {
		t.Fatalf("isProvisioned = %v, want true", req.IsProvisioned)
	}
	if req.Enabled == nil || !*req.Enabled {
		t.Fatalf("enabled = %v, want true", req.Enabled)
	}
	if fmt.Sprint(req.GroupBy) != "[namespace workload]" {
		t.Fatalf("groupBy = %v, want [namespace workload]", req.GroupBy)
	}
	n := req.Notifications
	if n == nil || n.WarningEnabled == nil || !*n.WarningEnabled || n.WarningPercent == nil || *n.WarningPercent != 70 ||
		n.BlockEnabled == nil || !*n.BlockEnabled || n.Method != "noNotifications" || n.ConnectedApps == nil || len(n.ConnectedApps) != 0 {
		t.Fatalf("notifications = %+v, want every field at its default", n)
	}

	state := logsQuotaTestStateModel(t, resp.State)
	if state.Notifications != nil {
		t.Fatalf("default notifications must stay null when the block is omitted, got %+v", state.Notifications)
	}
	if state.ID.ValueString() != "quota-1" || state.SettingsID.ValueString() != "logs" || !state.IsProvisioned.ValueBool() {
		t.Fatalf("state not mapped from the response: %+v", state)
	}
	if state.CreatedAt.ValueString() == "" || state.UpdatedBy.ValueString() != "terraform@example.com" {
		t.Fatalf("audit fields not mapped: %+v", state)
	}
}

func TestLogsQuotaUpdateSendsConnectedAppNotifications(t *testing.T) {
	mock := &logsQuotaMockClient{quota: logsQuotaTestAPIQuota(logsQuotaDefaultAPINotifications())}
	channelID := "C123"
	var diags diag.Diagnostics
	params := monitorV2ConnectedAppParamsType(context.Background(), models.ConnectedAppParams{
		"app-1": {Channels: []*models.ConnectedAppChannel{{ID: &channelID}}},
	}, &diags)
	plan := logsQuotaTestPlan()
	plan.Enabled = types.BoolValue(false)
	plan.Notifications = &logsQuotaNotificationsModel{
		Method:             types.StringValue("connectedApps"),
		ConnectedApps:      types.ListValueMust(types.StringType, stringValues([]string{"app-1"})),
		ConnectedAppParams: params,
		WarningEnabled:     types.BoolValue(false),
		WarningPercent:     types.Int64Value(90),
		BlockEnabled:       types.BoolValue(true),
	}
	prior := logsQuotaTestPlan()
	prior.ID = types.StringValue("quota-1")

	resp := &fwresource.UpdateResponse{State: tfsdk.State{Schema: logsQuotaTestSchemaState(t, plan).Schema}}
	(&logsQuotaResource{client: mock}).Update(context.Background(), fwresource.UpdateRequest{
		Plan:  tfsdk.Plan(logsQuotaTestSchemaState(t, plan)),
		State: logsQuotaTestSchemaState(t, prior),
	}, resp)

	if resp.Diagnostics.HasError() || diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v %v", resp.Diagnostics, diags)
	}
	if mock.updateID != "quota-1" {
		t.Fatalf("PUT went to %q, want quota-1", mock.updateID)
	}
	req := mock.updateReq
	if req.Enabled == nil || *req.Enabled {
		t.Fatalf("enabled = %v, want an explicit false", req.Enabled)
	}
	n := req.Notifications
	if n.Method != "connectedApps" || fmt.Sprint(n.ConnectedApps) != "[app-1]" || *n.WarningEnabled || *n.WarningPercent != 90 {
		t.Fatalf("notifications not mapped: %+v", n)
	}
	if got := n.ConnectedAppParams["app-1"].Channels; len(got) != 1 || *got[0].ID != "C123" {
		t.Fatalf("connected app params not mapped: %+v", n.ConnectedAppParams)
	}
	if !*req.IsProvisioned {
		t.Fatal("isProvisioned must be sent as true on update")
	}
}

func TestLogsQuotaReadReportsNotificationDrift(t *testing.T) {
	cases := []struct {
		name          string
		prior         *logsQuotaNotificationsModel
		api           *models.IngestionQuotaNotifications
		wantNullBlock bool
	}{
		{"omitted and default", nil, logsQuotaDefaultAPINotifications(), true},
		{"omitted but changed out of band", nil, &models.IngestionQuotaNotifications{WarningEnabled: true, WarningPercent: 50, BlockEnabled: true, Method: "noNotifications"}, false},
		{"declared with defaults", &logsQuotaNotificationsModel{}, logsQuotaDefaultAPINotifications(), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &logsQuotaMockClient{quota: logsQuotaTestAPIQuota(tc.api)}
			prior := logsQuotaTestPlan()
			prior.ID = types.StringValue("quota-1")
			if tc.prior != nil {
				prior.Notifications = &logsQuotaNotificationsModel{
					Method: types.StringValue("noNotifications"), ConnectedApps: types.ListNull(types.StringType),
					ConnectedAppParams: types.MapNull(types.ObjectType{AttrTypes: monitorV2ConnectedAppDeliveryOptionsAttrTypes()}),
					WarningEnabled:     types.BoolValue(true), WarningPercent: types.Int64Value(70), BlockEnabled: types.BoolValue(true),
				}
			}
			resp := &fwresource.ReadResponse{State: logsQuotaTestSchemaState(t, prior)}
			(&logsQuotaResource{client: mock}).Read(context.Background(), fwresource.ReadRequest{State: logsQuotaTestSchemaState(t, prior)}, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			state := logsQuotaTestStateModel(t, resp.State)
			if (state.Notifications == nil) != tc.wantNullBlock {
				t.Fatalf("notifications = %+v, want null block: %v", state.Notifications, tc.wantNullBlock)
			}
			if state.SettingsID.ValueString() != "logs" {
				t.Fatalf("settings_id must keep its configured value, got %v", state.SettingsID)
			}
		})
	}
}

func TestLogsQuotaKeepsEmptyConnectedAppValuesTheAPIStoresAsAbsent(t *testing.T) {
	paramsType := types.ObjectType{AttrTypes: monitorV2ConnectedAppDeliveryOptionsAttrTypes()}
	channelsType := types.ListType{ElemType: types.ObjectType{AttrTypes: monitorV2ConnectedAppChannelAttrTypes()}}
	emptyEntry := types.ObjectValueMust(paramsType.AttrTypes, map[string]attr.Value{
		"channels":           types.ListValueMust(channelsType.ElemType, nil),
		"team_id":            types.StringValue(""),
		"assignee_id":        types.StringNull(),
		"delegate_id":        types.StringNull(),
		"project_id":         types.StringNull(),
		"resolved_status_id": types.StringNull(),
		"label_ids":          types.ListValueMust(types.StringType, nil),
		"auto_resolve":       types.BoolValue(false),
	})
	cases := []struct {
		name      string
		planned   types.Map
		apiParams models.ConnectedAppParams
	}{
		{"empty map", types.MapValueMust(paramsType, map[string]attr.Value{}), nil},
		{"entry with empty lists and strings", types.MapValueMust(paramsType, map[string]attr.Value{"app-1": emptyEntry}), models.ConnectedAppParams{"app-1": {}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &logsQuotaMockClient{quota: logsQuotaTestAPIQuota(&models.IngestionQuotaNotifications{
				WarningEnabled: true, WarningPercent: 70, BlockEnabled: true, Method: "connectedApps",
				ConnectedApps: []string{"app-1"}, ConnectedAppParams: tc.apiParams,
			})}
			plan := logsQuotaTestPlan()
			plan.Notifications = &logsQuotaNotificationsModel{
				Method:             types.StringValue("connectedApps"),
				ConnectedApps:      types.ListValueMust(types.StringType, stringValues([]string{"app-1"})),
				ConnectedAppParams: tc.planned,
				WarningEnabled:     types.BoolValue(true),
				WarningPercent:     types.Int64Value(70),
				BlockEnabled:       types.BoolValue(true),
			}

			createResp := &fwresource.CreateResponse{State: tfsdk.State{Schema: logsQuotaTestSchemaState(t, plan).Schema}}
			(&logsQuotaResource{client: mock}).Create(context.Background(),
				fwresource.CreateRequest{Plan: tfsdk.Plan(logsQuotaTestSchemaState(t, plan))}, createResp)
			if createResp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", createResp.Diagnostics)
			}
			created := logsQuotaTestStateModel(t, createResp.State)
			if !created.Notifications.ConnectedAppParams.Equal(tc.planned) {
				t.Fatalf("connected_app_params after create = %v, want the planned %v", created.Notifications.ConnectedAppParams, tc.planned)
			}

			readResp := &fwresource.ReadResponse{State: createResp.State}
			(&logsQuotaResource{client: mock}).Read(context.Background(), fwresource.ReadRequest{State: createResp.State}, readResp)
			if readResp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", readResp.Diagnostics)
			}
			if got := logsQuotaTestStateModel(t, readResp.State).Notifications.ConnectedAppParams; !got.Equal(tc.planned) {
				t.Fatalf("connected_app_params after refresh = %v, want %v", got, tc.planned)
			}
		})
	}
}

func TestLogsQuotaReadReportsConnectedAppParamsDriftFromAnEmptyMap(t *testing.T) {
	channelID := "C123"
	mock := &logsQuotaMockClient{quota: logsQuotaTestAPIQuota(&models.IngestionQuotaNotifications{
		WarningEnabled: true, WarningPercent: 70, BlockEnabled: true, Method: "connectedApps", ConnectedApps: []string{"app-1"},
		ConnectedAppParams: models.ConnectedAppParams{"app-1": {Channels: []*models.ConnectedAppChannel{{ID: &channelID}}}},
	})}
	prior := logsQuotaTestPlan()
	prior.ID = types.StringValue("quota-1")
	prior.Notifications = &logsQuotaNotificationsModel{
		Method:             types.StringValue("connectedApps"),
		ConnectedApps:      types.ListValueMust(types.StringType, stringValues([]string{"app-1"})),
		ConnectedAppParams: types.MapValueMust(types.ObjectType{AttrTypes: monitorV2ConnectedAppDeliveryOptionsAttrTypes()}, map[string]attr.Value{}),
		WarningEnabled:     types.BoolValue(true),
		WarningPercent:     types.Int64Value(70),
		BlockEnabled:       types.BoolValue(true),
	}

	resp := &fwresource.ReadResponse{State: logsQuotaTestSchemaState(t, prior)}
	(&logsQuotaResource{client: mock}).Read(context.Background(), fwresource.ReadRequest{State: logsQuotaTestSchemaState(t, prior)}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if got := logsQuotaTestStateModel(t, resp.State).Notifications.ConnectedAppParams; len(got.Elements()) != 1 {
		t.Fatalf("connected_app_params = %v, want the app set out of band", got)
	}
}

func TestLogsQuotaReadRemovesQuotaThatNoLongerExists(t *testing.T) {
	mock := &logsQuotaMockClient{getErr: ErrNotFound}
	prior := logsQuotaTestPlan()
	prior.ID = types.StringValue("quota-1")
	resp := &fwresource.ReadResponse{State: logsQuotaTestSchemaState(t, prior)}
	(&logsQuotaResource{client: mock}).Read(context.Background(), fwresource.ReadRequest{State: logsQuotaTestSchemaState(t, prior)}, resp)

	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("a missing quota must be removed from state without an error: %v", resp.Diagnostics)
	}
}

func TestLogsQuotaReadWithoutIDRemovesItWithoutCallingTheAPI(t *testing.T) {
	mock := &logsQuotaMockClient{}
	prior := logsQuotaTestPlan()
	prior.ID = types.StringValue("")
	resp := &fwresource.ReadResponse{State: logsQuotaTestSchemaState(t, prior)}
	(&logsQuotaResource{client: mock}).Read(context.Background(), fwresource.ReadRequest{State: logsQuotaTestSchemaState(t, prior)}, resp)

	if mock.getCalled || !resp.State.Raw.IsNull() {
		t.Fatalf("getCalled = %v, state null = %v; want no call and a removed resource", mock.getCalled, resp.State.Raw.IsNull())
	}
}

func TestLogsQuotaDeleteDeletesTheQuota(t *testing.T) {
	mock := &logsQuotaMockClient{}
	prior := logsQuotaTestPlan()
	prior.ID = types.StringValue("quota-1")
	resp := &fwresource.DeleteResponse{}
	(&logsQuotaResource{client: mock}).Delete(context.Background(), fwresource.DeleteRequest{State: logsQuotaTestSchemaState(t, prior)}, resp)

	if resp.Diagnostics.HasError() || mock.deletedID != "quota-1" {
		t.Fatalf("deleted %q (%v), want quota-1", mock.deletedID, resp.Diagnostics)
	}
}

func TestLogsQuotaWarnsWhenSettingsAreNotReferenced(t *testing.T) {
	cases := []struct {
		name     string
		settings types.String
		wantWarn bool
	}{
		{"null", types.StringNull(), true},
		{"unknown until the settings are created", types.StringUnknown(), false},
		{"referenced", types.StringValue("logs"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config := logsQuotaTestPlan()
			config.SettingsID = tc.settings
			state := logsQuotaTestSchemaState(t, config)
			resp := &fwresource.ValidateConfigResponse{}
			(&logsQuotaResource{}).ValidateConfig(context.Background(),
				fwresource.ValidateConfigRequest{Config: tfsdk.Config(state)}, resp)

			warned := false
			for _, w := range resp.Diagnostics.Warnings() {
				warned = warned || w.Summary() == logsQuotaSettingsNotReferencedSummary
			}
			if warned != tc.wantWarn || resp.Diagnostics.HasError() {
				t.Fatalf("warned = %v, want %v (%v)", warned, tc.wantWarn, resp.Diagnostics)
			}
		})
	}
}

func TestLogsQuotaNotificationsValidation(t *testing.T) {
	apps := func(ids ...string) types.List { return types.ListValueMust(types.StringType, stringValues(ids)) }
	var diags diag.Diagnostics
	params := monitorV2ConnectedAppParamsType(context.Background(), models.ConnectedAppParams{"app-2": {}}, &diags)
	noParams := types.MapNull(types.ObjectType{AttrTypes: monitorV2ConnectedAppDeliveryOptionsAttrTypes()})
	cases := []struct {
		name    string
		method  types.String
		apps    types.List
		params  types.Map
		wantErr bool
	}{
		{"routes without apps", types.StringValue("notificationRoutes"), types.ListNull(types.StringType), noParams, false},
		{"default method with apps", types.StringNull(), apps("app-1"), noParams, true},
		{"routes with params", types.StringValue("notificationRoutes"), types.ListNull(types.StringType), params, true},
		{"connected apps without apps", types.StringValue("connectedApps"), types.ListNull(types.StringType), noParams, true},
		{"connected apps with empty apps", types.StringValue("connectedApps"), apps(), noParams, true},
		{"params for an app not listed", types.StringValue("connectedApps"), apps("app-1"), params, true},
		{"params for a listed app", types.StringValue("connectedApps"), apps("app-1", "app-2"), params, false},
		{"unknown method", types.StringUnknown(), apps("app-1"), params, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got diag.Diagnostics
			logsQuotaValidateNotifications(context.Background(), &logsQuotaNotificationsModel{
				Method: tc.method, ConnectedApps: tc.apps, ConnectedAppParams: tc.params,
			}, &got)
			if got.HasError() != tc.wantErr {
				t.Fatalf("HasError() = %v, want %v (%v)", got.HasError(), tc.wantErr, got)
			}
		})
	}
}

func TestLogsQuotaSchemaValidatesStaticAPIRules(t *testing.T) {
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	(&logsQuotaResource{}).Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}
	notifications := schemaResp.Schema.Blocks["notifications"].(rschema.SingleNestedBlock).Attributes
	int64Errs := func(a rschema.Attribute, v int64) bool {
		var resp validator.Int64Response
		for _, val := range a.(rschema.Int64Attribute).Validators {
			val.ValidateInt64(ctx, validator.Int64Request{ConfigValue: types.Int64Value(v)}, &resp)
		}
		return resp.Diagnostics.HasError()
	}
	stringErrs := func(a rschema.Attribute, v string) bool {
		var resp validator.StringResponse
		for _, val := range a.(rschema.StringAttribute).Validators {
			val.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(v)}, &resp)
		}
		return resp.Diagnostics.HasError()
	}
	setErrs := func(a rschema.Attribute, v ...string) bool {
		var resp validator.SetResponse
		for _, val := range a.(rschema.SetAttribute).Validators {
			val.ValidateSet(ctx, validator.SetRequest{ConfigValue: types.SetValueMust(types.StringType, stringValues(v))}, &resp)
		}
		return resp.Diagnostics.HasError()
	}

	cases := []struct {
		name    string
		gotErr  bool
		wantErr bool
	}{
		{"warning percent 1", int64Errs(notifications["warning_percent"], 1), false},
		{"warning percent 99", int64Errs(notifications["warning_percent"], 99), false},
		{"warning percent 0", int64Errs(notifications["warning_percent"], 0), true},
		{"warning percent 100", int64Errs(notifications["warning_percent"], 100), true},
		{"method connectedApps", stringErrs(notifications["method"], "connectedApps"), false},
		{"method email", stringErrs(notifications["method"], "email"), true},
		{"unit bytes", stringErrs(schemaResp.Schema.Attributes["unit"], "bytes"), false},
		{"unit lines", stringErrs(schemaResp.Schema.Attributes["unit"], "lines"), true},
		{"limit 0", int64Errs(schemaResp.Schema.Attributes["limit"], 0), true},
		{"group by every field", setErrs(schemaResp.Schema.Attributes["group_by"], logsQuotaGroupByFields...), false},
		{"group by pod", setErrs(schemaResp.Schema.Attributes["group_by"], "pod"), true},
		{"settings id logs", stringErrs(schemaResp.Schema.Attributes["settings_id"], "logs"), false},
		{"settings id traces", stringErrs(schemaResp.Schema.Attributes["settings_id"], "traces"), true},
	}
	for _, tc := range cases {
		if tc.gotErr != tc.wantErr {
			t.Errorf("%s: error = %v, want %v", tc.name, tc.gotErr, tc.wantErr)
		}
	}
}

func TestAccLogsQuotaResource(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-acc-quota")
	workload := acctest.RandomWithPrefix("tf-acc-workload")
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckLogsQuotaDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccLogsQuotaConfig(name, workload, 1000, `group_by = ["namespace"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("groundcover_logs_quota.test", "id"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "limit", "1000"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "enabled", "true"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "group_by.#", "1"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "is_provisioned", "true"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "settings_id", "logs"),
					resource.TestCheckNoResourceAttr("groundcover_logs_quota.test", "notifications.method"),
					resource.TestCheckResourceAttrSet("groundcover_logs_quota.test", "created_by"),
					resource.TestCheckResourceAttrSet("groundcover_logs_quota.test", "created_at"),
				),
			},
			{ResourceName: "groundcover_logs_quota.test", ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"settings_id"}},
			{
				Config: testAccLogsQuotaConfig(name+"-updated", workload, 5000, `
  enabled  = false
  group_by = ["workload", "namespace"]
  notifications {
    method          = "notificationRoutes"
    warning_percent = 90
    block_enabled   = false
  }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "name", name+"-updated"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "limit", "5000"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "enabled", "false"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "group_by.#", "2"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "notifications.method", "notificationRoutes"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "notifications.warning_percent", "90"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "notifications.block_enabled", "false"),
				),
			},
			{
				Config: testAccLogsQuotaConfig(name+"-updated", workload, 5000, `
  enabled  = false
  group_by = ["namespace", "workload"]
  notifications {
    method          = "notificationRoutes"
    warning_percent = 90
    block_enabled   = false
  }`),
				PlanOnly: true,
			},
		},
	})
}

func TestAccLogsQuotaResource_disappears(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-acc-quota-disappears")
	workload := acctest.RandomWithPrefix("tf-acc-workload")
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:             testAccLogsQuotaConfig(name, workload, 1000, ""),
			Check:              testAccDeleteLogsQuotaOutOfBand("groundcover_logs_quota.test"),
			ExpectNonEmptyPlan: true,
		}},
	})
}

func TestAccLogsQuotaResource_omittedOptionalsHaveNoDiff(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-acc-quota-minimal")
	workload := acctest.RandomWithPrefix("tf-acc-workload")
	config := fmt.Sprintf(`
resource "groundcover_logs_quota" "test" {
  name  = %[1]q
  query = "workload:\"%[2]s\""
  unit  = "bytes"
  limit = 1048576
}
`, name, workload)
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: testAccCheckLogsQuotaDestroyed,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "description", ""),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "group_by.#", "0"),
					resource.TestCheckResourceAttr("groundcover_logs_quota.test", "is_provisioned", "true"),
				),
			},
			{Config: config, PlanOnly: true},
		},
	})
}

func testAccLogsQuotaConfig(name, workload string, limit int, extra string) string {
	return fmt.Sprintf(`
resource "groundcover_logs_quota_settings" "logs" {
  interval = "hour"
}

resource "groundcover_logs_quota" "test" {
  name        = %[1]q
  description = "Managed by Terraform acceptance tests"
  query       = "workload:\"%[2]s\""
  unit        = "count"
  limit       = %[3]d
  settings_id = groundcover_logs_quota_settings.logs.id
  %[4]s
}
`, name, workload, limit, extra)
}

func testAccLogsQuotaClient() (ApiClient, error) {
	apiURL := os.Getenv("GROUNDCOVER_API_URL")
	if apiURL == "" {
		apiURL = "https://api.groundcover.com"
	}
	return NewSdkClientWrapper(context.Background(), apiURL, os.Getenv("GROUNDCOVER_API_KEY"), os.Getenv("GROUNDCOVER_BACKEND_ID"))
}

func testAccDeleteLogsQuotaOutOfBand(name string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources[name]
		if !ok || resourceState.Primary.ID == "" {
			return fmt.Errorf("logs quota %q has no ID", name)
		}
		client, err := testAccLogsQuotaClient()
		if err != nil {
			return fmt.Errorf("failed to create client: %w", err)
		}
		return client.DeleteLogsQuota(context.Background(), resourceState.Primary.ID)
	}
}

func testAccCheckLogsQuotaDestroyed(state *terraform.State) error {
	client, err := testAccLogsQuotaClient()
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}
	for _, rs := range state.RootModule().Resources {
		if rs.Type != "groundcover_logs_quota" {
			continue
		}
		_, err := client.GetLogsQuota(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("logs quota %s still exists", rs.Primary.ID)
		}
		if err != ErrNotFound {
			return err
		}
	}
	return nil
}
