package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanIsProvisionedTrue(t *testing.T) {
	present := tftypes.NewValue(tftypes.Object{}, map[string]tftypes.Value{})
	absent := tftypes.NewValue(tftypes.Object{}, nil)

	cases := []struct {
		name        string
		plan, state tftypes.Value
		stateValue  types.Bool
		planValue   types.Bool // framework's plan before the modifier
		want        types.Bool
	}{
		{"destroy", absent, present, types.BoolValue(false), types.BoolNull(), types.BoolNull()},
		{"create", present, absent, types.BoolNull(), types.BoolUnknown(), types.BoolValue(true)},
		{"stored false", present, present, types.BoolValue(false), types.BoolValue(false), types.BoolValue(true)},
		{"stored true, other change", present, present, types.BoolValue(true), types.BoolUnknown(), types.BoolValue(true)},
		{"stored null, no change", present, present, types.BoolNull(), types.BoolNull(), types.BoolNull()},
		{"stored null, other change", present, present, types.BoolNull(), types.BoolUnknown(), types.BoolUnknown()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := &planmodifier.BoolResponse{PlanValue: tc.planValue}
			planIsProvisionedTrue{}.PlanModifyBool(context.Background(), planmodifier.BoolRequest{
				Plan:       tfsdk.Plan{Raw: tc.plan},
				State:      tfsdk.State{Raw: tc.state},
				StateValue: tc.stateValue,
				PlanValue:  tc.planValue,
			}, resp)
			assert.Equal(t, tc.want, resp.PlanValue)
		})
	}
}

func TestGetMonitorReadsDetails(t *testing.T) {
	type reply struct {
		status int
		ctype  string
		body   string
	}
	// gin answers an unknown route with a plain-text 404; the handlers answer a missing
	// monitor with an empty-body 404 (AbortWithStatus).
	routeMissing := reply{http.StatusNotFound, "text/plain", "404 page not found"}
	monitorMissing := reply{http.StatusNotFound, "", ""}
	yes, no := true, false
	cases := []struct {
		name              string
		details, yamlGet  reply
		wantYaml          string
		wantIsProvisioned *bool
		wantErr           error
	}{
		{"provisioned", reply{http.StatusOK, "application/json", `{"data":"title: x\n","isProvisioned":true}`}, monitorMissing, "title: x\n", &yes, nil},
		{"not provisioned", reply{http.StatusOK, "application/json", `{"data":"title: x\n","isProvisioned":false}`}, monitorMissing, "title: x\n", &no, nil},
		{"backend without details route", routeMissing, reply{http.StatusOK, "application/x-yaml", "title: x\n"}, "title: x\n", nil, nil},
		{"monitor gone", monitorMissing, monitorMissing, "", nil, ErrNotFound},
		{"monitor gone on old backend", routeMissing, monitorMissing, "", nil, ErrNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/monitors/mon-1/details":
					w.Header().Set("Content-Type", tc.details.ctype)
					w.WriteHeader(tc.details.status)
					_, _ = w.Write([]byte(tc.details.body))
				case "/api/monitors/mon-1":
					w.Header().Set("Content-Type", tc.yamlGet.ctype)
					w.WriteHeader(tc.yamlGet.status)
					_, _ = w.Write([]byte(tc.yamlGet.body))
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
			}))
			defer server.Close()

			client, err := NewSdkClientWrapper(t.Context(), server.URL, "test-key", "test-backend")
			require.NoError(t, err)

			gotYaml, gotIsProvisioned, err := client.GetMonitor(t.Context(), "mon-1")
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantYaml, string(gotYaml))
			assert.Equal(t, tc.wantIsProvisioned, gotIsProvisioned)
		})
	}
}

// Crossplane reads with an empty id before it creates; that must report "not found" without an API call.
func TestMonitorReadWithEmptyIDRemovesFromState(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	client, err := NewSdkClientWrapper(t.Context(), server.URL, "test-key", "test-backend")
	require.NoError(t, err)

	ctx := t.Context()
	cases := []struct {
		name string
		res  resource.Resource
	}{
		{"groundcover_monitor", &monitorResource{client: client}},
		{"groundcover_monitor_v2", &monitorV2Resource{client: client}},
		{"groundcover_monitor_v2_json", &monitorV2JsonResource{client: client}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schemaResp := &resource.SchemaResponse{}
			tc.res.Schema(ctx, resource.SchemaRequest{}, schemaResp)
			objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
			attrs := map[string]tftypes.Value{}
			for name, typ := range objType.AttributeTypes {
				attrs[name] = tftypes.NewValue(typ, nil)
			}
			attrs["id"] = tftypes.NewValue(tftypes.String, "")
			state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, attrs)}

			resp := &resource.ReadResponse{State: state}
			tc.res.Read(ctx, resource.ReadRequest{State: state}, resp)

			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
			assert.True(t, resp.State.Raw.IsNull(), "resource should be removed from state")
		})
	}
}
