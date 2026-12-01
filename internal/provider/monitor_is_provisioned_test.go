package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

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

func TestGetMonitorIsProvisioned(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		ctype   string
		body    string
		want    bool
		wantErr error
	}{
		{"true", http.StatusOK, "application/json", `{"data":"title: x\n","isProvisioned":true}`, true, nil},
		{"false", http.StatusOK, "application/x-yaml", `{"data":"title: x\n","isProvisioned":false}`, false, nil},
		{"route missing", http.StatusNotFound, "text/plain", `404 page not found`, false, ErrNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/monitors/mon-1/details" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", tc.ctype)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			client, err := NewSdkClientWrapper(t.Context(), server.URL, "test-key", "test-backend")
			require.NoError(t, err)

			got, err := client.GetMonitorIsProvisioned(t.Context(), "mon-1")
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
