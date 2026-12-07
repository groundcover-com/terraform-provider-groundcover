// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	openapiClient "github.com/go-openapi/runtime/client"
	"github.com/go-openapi/strfmt"
	goclient "github.com/groundcover-com/groundcover-sdk-go/pkg/client"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	gcsdktransport "github.com/groundcover-com/groundcover-sdk-go/pkg/transport"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkillRequestFromModelIsOrganizational(t *testing.T) {
	req := skillRequestFromModel(skillResourceModel{
		Name: types.StringValue("incident-response"), WhenToUse: types.StringValue("When investigating an incident"),
		Description: types.StringValue("Incident workflow"), Instructions: types.StringValue("Inspect alerts and summarize evidence."),
	})
	if req.IsOrganizational == nil || !*req.IsOrganizational {
		t.Fatal("IsOrganizational must always be true")
	}
	if req.Name == nil || *req.Name != "incident-response" || req.Instructions == nil || *req.Instructions == "" {
		t.Fatalf("unexpected request mapping: %#v", req)
	}
}

func TestSkillModelFromAPI(t *testing.T) {
	id, name, whenToUse, instructions := "skill-id", "incident-response", "During incidents", "Follow the runbook"
	createdAt, updatedAt := "2026-07-13T10:00:00Z", "2026-07-13T11:00:00Z"
	revision := int64(2)
	organizational, provisioned := true, true
	description, identifier, createdBy, updatedBy := "description", "/incident-response#skill-id", "creator", "updater"
	model, diags := skillModelFromAPI(&models.AgentSkillDetail{
		ID: &id, Name: &name, WhenToUse: &whenToUse, Instructions: &instructions,
		Description: &description, Identifier: &identifier, Revision: &revision,
		IsOrganizational: &organizational, IsProvisioned: &provisioned,
		CreatedAt: &createdAt, CreatedBy: &createdBy, UpdatedAt: &updatedAt, UpdatedBy: &updatedBy,
	})
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags.Errors())
	}
	if model.ID.ValueString() != id || model.Revision.ValueInt64() != revision || !model.IsProvisioned.ValueBool() {
		t.Fatalf("unexpected model: %#v", model)
	}
}

func TestSkillModelFromAPIRejectsMissingRequiredFields(t *testing.T) {
	_, diags := skillModelFromAPI(&models.AgentSkillDetail{})
	if !diags.HasError() {
		t.Fatal("expected diagnostics for a malformed API response")
	}
}

func TestSkillStringValidators(t *testing.T) {
	tests := []struct {
		name      string
		validator validator.String
		value     string
		wantError bool
	}{
		{name: "instructions accept multiline content", validator: nonWhitespaceStringValidator{}, value: "\nFollow the runbook.\n"},
		{name: "instructions reject whitespace only", validator: nonWhitespaceStringValidator{}, value: " \n\t", wantError: true},
		{name: "trimmed value accepted", validator: trimmedStringValidator{}, value: "incident-response"},
		{name: "leading whitespace rejected", validator: trimmedStringValidator{}, value: " incident-response", wantError: true},
		{name: "empty optional description accepted", validator: trimmedStringValidator{allowEmpty: true}, value: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := validator.StringRequest{ConfigValue: types.StringValue(tt.value), Path: path.Root("value")}
			var response validator.StringResponse
			tt.validator.ValidateString(context.Background(), request, &response)
			if response.Diagnostics.HasError() != tt.wantError {
				t.Fatalf("HasError() = %t, want %t; diagnostics: %v", response.Diagnostics.HasError(), tt.wantError, response.Diagnostics)
			}
		})
	}
}

const (
	skillsVersionRead = "GET /prefix/api/system/is-latest-version"
	skillsCollection  = "/prefix/api/agent/skills"
	skillResponse     = `{"status":"ok","skill":{"id":"skill-id","name":"triage","is_organizational":true}}`
	skillContent      = `"name":"triage","when_to_use":"during incidents","instructions":"inspect alerts","description":"workflow"`
)

type skillHTTPExchange struct {
	request  string
	status   int
	response string
	wantBody string
}

func newSkillHTTPTestClient(t *testing.T, exchanges ...skillHTTPExchange) ApiClient {
	t.Helper()
	const testKey, backendID = "test-key", "test-backend"
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := r.Method + " " + r.URL.Path
		index := int(calls.Add(1)) - 1
		if index >= len(exchanges) || request != exchanges[index].request {
			t.Errorf("unexpected request #%d: %s", index+1, request)
			http.NotFound(w, r)
			return
		}
		want := exchanges[index]
		assert.Equal(t, "Bearer "+testKey, r.Header.Get("Authorization"), request)
		assert.Equal(t, backendID, r.Header.Get("X-Backend-Id"), request)
		if request != skillsVersionRead {
			assert.Equal(t, terraformProviderUserAgent, r.UserAgent(), request)
		}
		if want.wantBody != "" {
			body, err := io.ReadAll(r.Body)
			if assert.NoError(t, err) {
				assert.JSONEq(t, want.wantBody, string(body), request)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(want.status)
		_, _ = io.WriteString(w, want.response)
	}))
	t.Cleanup(func() {
		server.Close()
		assert.Equal(t, len(exchanges), int(calls.Load()), "number of HTTP requests")
	})
	client, err := NewSdkClientWrapper(t.Context(), server.URL+"/prefix", testKey, backendID)
	require.NoError(t, err)
	client.(*SdkClientWrapper).scopedSkillWritesMinVersion = "1.2.3"
	return client
}

func TestSkillHTTPWriteRoutes(t *testing.T) {
	const content = "{" + skillContent + "}"
	const organizational = "{" + skillContent + `,"is_organizational":true}`
	for _, tt := range []struct {
		name, version, collection, createBody string
	}{
		{"older backend", "1.2.2", skillsCollection, organizational},
		{"at release floor", "1.2.3", skillsCollection + "/org", content},
	} {
		t.Run(tt.name, func(t *testing.T) {
			probe := skillHTTPExchange{request: skillsVersionRead, status: http.StatusOK, response: fmt.Sprintf(`{"version":%q,"isLatestVersion":true}`, tt.version)}
			client := newSkillHTTPTestClient(t,
				probe, skillHTTPExchange{"POST " + tt.collection, http.StatusOK, skillResponse, tt.createBody},
				skillHTTPExchange{request: "GET " + skillsCollection + "/skill-id", status: http.StatusOK, response: skillResponse},
				probe, skillHTTPExchange{"PUT " + tt.collection + "/skill-id", http.StatusOK, skillResponse, organizational},
				probe, skillHTTPExchange{request: "DELETE " + tt.collection + "/skill-id", status: http.StatusOK, response: `{"status":"ok"}`},
			)
			req := skillRequestFromModel(skillResourceModel{
				Name: types.StringValue("triage"), WhenToUse: types.StringValue("during incidents"),
				Description: types.StringValue("workflow"), Instructions: types.StringValue("inspect alerts"),
			})
			created, err := client.CreateSkill(t.Context(), req)
			require.NoError(t, err)
			require.NotNil(t, created.ID)
			read, err := client.GetSkill(t.Context(), *created.ID)
			require.NoError(t, err)
			require.Equal(t, created.ID, read.ID)
			updated, err := client.UpdateSkill(t.Context(), *created.ID, req)
			require.NoError(t, err)
			require.Equal(t, created.ID, updated.ID)
			require.NoError(t, client.DeleteSkill(t.Context(), *created.ID))
		})
	}
}

func TestSkillDeleteOnUnversionedBackendUsesSharedEndpoint(t *testing.T) {
	for _, tt := range []struct {
		name, response string
		status         int
	}{
		{"no version endpoint", `{"message":"not found"}`, http.StatusNotFound},
		{"no version field", `{}`, http.StatusOK},
		{"incomplete release", `{"version":"2.0"}`, http.StatusOK},
		{"non-semver backend", `{"version":"direct","isLatestVersion":true}`, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := newSkillHTTPTestClient(t,
				skillHTTPExchange{request: skillsVersionRead, status: tt.status, response: tt.response},
				skillHTTPExchange{request: "DELETE " + skillsCollection + "/skill-id", status: http.StatusOK, response: `{"status":"ok"}`},
			)
			require.NoError(t, client.DeleteSkill(t.Context(), "skill-id"))
		})
	}
}

func TestSkillScopedDeleteErrors(t *testing.T) {
	const missing = `{"detail":"unavailable"}`
	for _, tt := range []struct {
		name                     string
		deleteStatus, readStatus int
		readResponse             string
		wantError                bool
	}{
		{"forbidden write is final", http.StatusForbidden, 0, "", true},
		{"shared read confirms the skill is absent", http.StatusNotFound, http.StatusNotFound, missing, false},
		{"scoped route missing but skill still exists", http.StatusNotFound, http.StatusOK, skillResponse, true},
		{"shared read fails", http.StatusNotFound, http.StatusForbidden, `{"message":"forbidden"}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			exchanges := []skillHTTPExchange{
				{request: skillsVersionRead, status: http.StatusOK, response: `{"version":"1.2.4"}`},
				{request: "DELETE " + skillsCollection + "/org/skill-id", status: tt.deleteStatus, response: missing},
			}
			if tt.readStatus != 0 {
				exchanges = append(exchanges, skillHTTPExchange{request: "GET " + skillsCollection + "/skill-id", status: tt.readStatus, response: tt.readResponse})
			}
			client := newSkillHTTPTestClient(t, exchanges...)
			err := client.DeleteSkill(t.Context(), "skill-id")
			if tt.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestDeleteSkillTreatsNotFoundAsSuccess(t *testing.T) {
	client := newSkillSDKTestClient(roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNotFound, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"status":"error","message":"not found"}`)), Request: r,
		}, nil
	}))
	if err := client.DeleteSkill(context.Background(), "missing-skill-id"); err != nil {
		t.Fatalf("DeleteSkill() error for missing Skill: %v", err)
	}
}

func TestSkillClientRejectsMissingSkillPayload(t *testing.T) {
	client := newSkillSDKTestClient(roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"status":"ok"}`)), Request: r,
		}, nil
	}))
	name, whenToUse, instructions, organizational := "name", "when", "do", true
	request := &models.AgentSkillRequest{
		Name: &name, WhenToUse: &whenToUse, Instructions: &instructions, IsOrganizational: &organizational,
	}
	tests := []struct {
		name string
		call func() error
	}{
		{name: "create", call: func() error { _, err := client.CreateSkill(context.Background(), request); return err }},
		{name: "get", call: func() error { _, err := client.GetSkill(context.Background(), "skill-id"); return err }},
		{name: "update", call: func() error { _, err := client.UpdateSkill(context.Background(), "skill-id", request); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil || !strings.Contains(err.Error(), "response payload was nil") {
				t.Fatalf("call error = %v, want missing-payload error", err)
			}
		})
	}
}

func newSkillSDKTestClient(baseTransport http.RoundTripper) *SdkClientWrapper {
	sdkHTTPTransport := gcsdktransport.NewTransport("api-key", "backend-id", baseTransport, 0, time.Millisecond, time.Millisecond, nil)
	runtimeTransport := openapiClient.New("api.groundcover.com", "/", []string{"https"})
	runtimeTransport.Transport = sdkHTTPTransport
	return &SdkClientWrapper{sdkClient: goclient.New(runtimeTransport, strfmt.Default)}
}

func TestAccSkillResource(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-skill")
	updatedName := name + "-updated"
	const initialWhenToUse = "Use while investigating incidents"
	const initialDescription = "Managed by Terraform acceptance tests"
	const initialInstructions = "Start with active alerts."
	const updatedWhenToUse = "Use during incident response"
	const updatedDescription = "Updated by Terraform acceptance tests"
	const updatedInstructions = "Inspect alerts, then summarize evidence."
	var initialRevision int64
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSkillConfig(name, initialWhenToUse, initialDescription, initialInstructions),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("groundcover_skill.test", "id"),
					resource.TestCheckResourceAttr("groundcover_skill.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_skill.test", "when_to_use", initialWhenToUse),
					resource.TestCheckResourceAttr("groundcover_skill.test", "description", initialDescription),
					resource.TestCheckResourceAttr("groundcover_skill.test", "instructions", initialInstructions),
					resource.TestCheckResourceAttrSet("groundcover_skill.test", "identifier"),
					resource.TestCheckResourceAttr("groundcover_skill.test", "is_organizational", "true"),
					resource.TestCheckResourceAttr("groundcover_skill.test", "is_provisioned", "true"),
					resource.TestCheckResourceAttrSet("groundcover_skill.test", "revision"),
					resource.TestCheckResourceAttrSet("groundcover_skill.test", "created_at"),
					resource.TestCheckResourceAttrSet("groundcover_skill.test", "updated_at"),
					testAccCaptureSkillRevision("groundcover_skill.test", &initialRevision),
				),
			},
			{ResourceName: "groundcover_skill.test", ImportState: true, ImportStateVerify: true},
			{
				Config: testAccSkillConfig(updatedName, updatedWhenToUse, updatedDescription, updatedInstructions),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_skill.test", "name", updatedName),
					resource.TestCheckResourceAttr("groundcover_skill.test", "when_to_use", updatedWhenToUse),
					resource.TestCheckResourceAttr("groundcover_skill.test", "description", updatedDescription),
					resource.TestCheckResourceAttr("groundcover_skill.test", "instructions", updatedInstructions),
					testAccCheckSkillRevisionAdvanced("groundcover_skill.test", &initialRevision),
				),
			},
			{
				Config: testAccSkillConfigWithoutDescription(updatedName, updatedWhenToUse, updatedInstructions),
				Check:  resource.TestCheckResourceAttr("groundcover_skill.test", "description", ""),
			},
			{
				Config:             testAccSkillConfigWithoutDescription(updatedName, updatedWhenToUse, updatedInstructions),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func TestAccSkillResource_disappears(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-skill-disappears")
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccSkillConfig(name, "Use during incident response", "Managed by Terraform acceptance tests", "Inspect active alerts."),
			Check: resource.ComposeAggregateTestCheckFunc(
				testAccCheckSkillResourceDisappears("groundcover_skill.test"),
			),
			ExpectNonEmptyPlan: true,
		}},
	})
}

func TestAccSkillResource_outOfBandDrift(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-skill-drift")
	const whenToUse = "Use during incident response"
	const description = "Managed by Terraform acceptance tests"
	const instructions = "Inspect active alerts."
	var skillID string
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSkillConfig(name, whenToUse, description, instructions),
				Check:  testAccCaptureSkillID("groundcover_skill.test", &skillID),
			},
			{
				PreConfig: func() {
					if err := testAccUpdateSkillOutOfBand(skillID, name+"-remote", "Remote use case", "Remote description", "Remote instructions"); err != nil {
						t.Fatalf("updating Skill out of band: %v", err)
					}
				},
				Config: testAccSkillConfig(name, whenToUse, description, instructions),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_skill.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_skill.test", "when_to_use", whenToUse),
					resource.TestCheckResourceAttr("groundcover_skill.test", "description", description),
					resource.TestCheckResourceAttr("groundcover_skill.test", "instructions", instructions),
				),
			},
			{
				Config:             testAccSkillConfig(name, whenToUse, description, instructions),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}

func testAccSkillConfig(name, whenToUse, description, instructions string) string {
	return fmt.Sprintf(`
resource "groundcover_skill" "test" {
  name         = %[1]q
  when_to_use  = %[2]q
  description  = %[3]q
  instructions = %[4]q
}
`, name, whenToUse, description, instructions)
}

func testAccSkillConfigWithoutDescription(name, whenToUse, instructions string) string {
	return fmt.Sprintf(`
resource "groundcover_skill" "test" {
  name         = %[1]q
  when_to_use  = %[2]q
  instructions = %[3]q
}
`, name, whenToUse, instructions)
}

func testAccCaptureSkillID(name string, skillID *string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources[name]
		if !ok || resourceState.Primary.ID == "" {
			return fmt.Errorf("Skill resource %q has no ID", name)
		}
		*skillID = resourceState.Primary.ID
		return nil
	}
}

func testAccCaptureSkillRevision(name string, revision *int64) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("Skill resource %q not found", name)
		}
		parsed, err := strconv.ParseInt(resourceState.Primary.Attributes["revision"], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid Skill revision: %w", err)
		}
		*revision = parsed
		return nil
	}
}

func testAccCheckSkillRevisionAdvanced(name string, previous *int64) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		var current int64
		if err := testAccCaptureSkillRevision(name, &current)(state); err != nil {
			return err
		}
		if current <= *previous {
			return fmt.Errorf("Skill revision = %d, want greater than %d after update", current, *previous)
		}
		return nil
	}
}

func testAccUpdateSkillOutOfBand(id, name, whenToUse, description, instructions string) error {
	apiURL := os.Getenv("GROUNDCOVER_API_URL")
	if apiURL == "" {
		apiURL = "https://api.groundcover.com"
	}
	client, err := NewSdkClientWrapper(context.Background(), apiURL, os.Getenv("GROUNDCOVER_API_KEY"), os.Getenv("GROUNDCOVER_BACKEND_ID"))
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}
	organizational := true
	_, err = client.UpdateSkill(context.Background(), id, &models.AgentSkillRequest{
		Name: &name, WhenToUse: &whenToUse, Description: &description, Instructions: &instructions, IsOrganizational: &organizational,
	})
	return err
}

func testAccCheckSkillResourceDisappears(name string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		resourceState, ok := state.RootModule().Resources[name]
		if !ok || resourceState.Primary.ID == "" {
			return fmt.Errorf("Skill resource %q has no ID", name)
		}
		apiURL := os.Getenv("GROUNDCOVER_API_URL")
		if apiURL == "" {
			apiURL = "https://api.groundcover.com"
		}
		client, err := NewSdkClientWrapper(context.Background(), apiURL, os.Getenv("GROUNDCOVER_API_KEY"), os.Getenv("GROUNDCOVER_BACKEND_ID"))
		if err != nil {
			return fmt.Errorf("failed to create client: %w", err)
		}
		return client.DeleteSkill(context.Background(), resourceState.Primary.ID)
	}
}

// TestAccSkillResource_edgeValues guards against a perpetual diff when the
// Optional+Computed description is set explicitly to "".
func TestAccSkillResource_edgeValues(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-skill-edge")
	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) }, ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSkillConfig_edgeValues(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_skill.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_skill.test", "description", ""),
				),
			},
		},
	})
}

func testAccSkillConfig_edgeValues(name string) string {
	return testAccSkillConfig(name, "Use while investigating incidents", "", "Start with active alerts.")
}
