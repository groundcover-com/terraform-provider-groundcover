// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccIngestionKeyResource(t *testing.T) {
	name := acctest.RandomWithPrefix("test-ingestionkey")
	updatedName := acctest.RandomWithPrefix("test-ingestionkey-updated")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckIngestionKey(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactoriesWithInCloudBackend(t),
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccIngestionKeyResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_ingestionkey.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_ingestionkey.test", "type", "sensor"),
					resource.TestCheckResourceAttrSet("groundcover_ingestionkey.test", "key"),
					// creation_date is deprecated and no longer provided by API v1.84.0+
					// The field exists in schema but is always null/empty
					resource.TestCheckResourceAttrSet("groundcover_ingestionkey.test", "created_by"),
				),
			},
			// ImportState testing
			{
				ResourceName:            "groundcover_ingestionkey.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"key"},                         // Ingestion key is sensitive and not returned on import
				Config:                  testAccIngestionKeyResourceConfig(name), // Ensure same config for import
			},
			// Update and Read testing
			{
				Config: testAccIngestionKeyResourceConfig(updatedName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_ingestionkey.test", "name", updatedName),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func TestAccIngestionKeyResource_disappears(t *testing.T) {
	name := acctest.RandomWithPrefix("test-ingestionkey")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckIngestionKey(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactoriesWithInCloudBackend(t),
		Steps: []resource.TestStep{
			{
				Config: testAccIngestionKeyResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckIngestionKeyResourceExists("groundcover_ingestionkey.test"),
					testAccCheckIngestionKeyResourceDisappears("groundcover_ingestionkey.test"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccIngestionKeyResourceConfig(name string) string {
	return testAccIngestionKeyResourceConfigWithType(name, "sensor")
}

func testAccIngestionKeyResourceConfigWithType(name, keyType string) string {
	return fmt.Sprintf(`
resource "groundcover_ingestionkey" "test" {
  name = %[1]q
  type = %[2]q
}
`, name, keyType)
}

func testAccCheckIngestionKeyResourceExists(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Ingestion Key ID is set")
		}

		return nil
	}
}

func testAccCheckIngestionKeyResourceDisappears(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Ingestion Key ID is set")
		}

		// Create a provider client to delete the resource
		ctx := context.Background()

		// Get environment variables for client configuration
		apiKey := os.Getenv("GROUNDCOVER_API_KEY")
		orgName := os.Getenv("GROUNDCOVER_BACKEND_ID") // Use current backend ID (which should be set to in-cloud backend during test)
		apiURL := os.Getenv("GROUNDCOVER_API_URL")
		if apiURL == "" {
			apiURL = "https://api.groundcover.io"
		}

		// Create the client wrapper
		client, err := NewSdkClientWrapper(ctx, apiURL, apiKey, orgName)
		if err != nil {
			return fmt.Errorf("Failed to create client: %v", err)
		}

		// For ingestion keys, the ID is the name (see ImportState implementation)
		ingestionKeyName := rs.Primary.ID

		// Create delete request using the SDK pattern
		deleteReq := &models.DeleteIngestionKeyRequest{
			Name: &ingestionKeyName,
		}

		// Delete the resource using the client
		if err := client.DeleteIngestionKey(ctx, deleteReq); err != nil {
			return fmt.Errorf("Failed to delete ingestion key: %v", err)
		}

		// Wait for API consistency - ingestion key deletions take time to propagate
		// This matches the pattern you found in the SDK testing
		time.Sleep(10 * time.Second)

		return nil
	}
}

// testAccPreCheckIngestionKey verifies that required environment variables are set for ingestion key tests
func testAccPreCheckIngestionKey(t *testing.T) {
	if v := os.Getenv("GROUNDCOVER_API_KEY"); v == "" {
		t.Fatal("GROUNDCOVER_API_KEY must be set for acceptance tests")
	}
	if v := os.Getenv("GROUNDCOVER_INCLOUD_BACKEND_ID"); v == "" {
		t.Skip("Ingestion key tests require GROUNDCOVER_INCLOUD_BACKEND_ID env var for in-cloud backend - skipping")
	}
}

// testAccProtoV6ProviderFactoriesWithInCloudBackend creates provider factories that use the in-cloud backend
func testAccProtoV6ProviderFactoriesWithInCloudBackend(t *testing.T) map[string]func() (tfprotov6.ProviderServer, error) {
	// Skip if not running acceptance tests
	if os.Getenv("TF_ACC") == "" {
		return testAccProtoV6ProviderFactories
	}

	// Temporarily override GROUNDCOVER_BACKEND_ID with the in-cloud backend ID
	inCloudBackendId := os.Getenv("GROUNDCOVER_INCLOUD_BACKEND_ID")
	if inCloudBackendId == "" {
		t.Fatal("GROUNDCOVER_INCLOUD_BACKEND_ID must be set for ingestion key tests")
	}

	// Store original value to restore later
	originalBackendID := os.Getenv("GROUNDCOVER_BACKEND_ID")

	// Set the in-cloud backend ID and set up cleanup ONCE for the entire test
	if err := os.Setenv("GROUNDCOVER_BACKEND_ID", inCloudBackendId); err != nil {
		t.Fatalf("Failed to set GROUNDCOVER_BACKEND_ID: %v", err)
	}
	t.Cleanup(func() {
		if originalBackendID != "" {
			if err := os.Setenv("GROUNDCOVER_BACKEND_ID", originalBackendID); err != nil {
				t.Errorf("Failed to restore GROUNDCOVER_BACKEND_ID: %v", err)
			}
		} else {
			if err := os.Unsetenv("GROUNDCOVER_BACKEND_ID"); err != nil {
				t.Errorf("Failed to unset GROUNDCOVER_BACKEND_ID: %v", err)
			}
		}
	})

	// Create provider factory
	factories := map[string]func() (tfprotov6.ProviderServer, error){
		"groundcover": func() (tfprotov6.ProviderServer, error) {
			return providerserver.NewProtocol6WithError(New("test")())()
		},
	}

	return factories
}

// TestAccIngestionKeyResource_edgeValues guards against a perpetual diff when the
// Optional+Computed tags list is set explicitly to [].
func TestAccIngestionKeyResource_edgeValues(t *testing.T) {
	name := acctest.RandomWithPrefix("test-ingestionkey-edge")

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckIngestionKey(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactoriesWithInCloudBackend(t),
		Steps: []resource.TestStep{
			{
				Config: testAccIngestionKeyResourceConfig_edgeValues(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_ingestionkey.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_ingestionkey.test", "tags.#", "0"),
				),
			},
		},
	})
}

func testAccIngestionKeyResourceConfig_edgeValues(name string) string {
	return fmt.Sprintf(`
resource "groundcover_ingestionkey" "test" {
  name = %[1]q
  type = "sensor"
  tags = []
}
`, name)
}

// An env of "" and an omitted env scope a key differently, so the backend must keep them apart through create,
// import and refresh, and moving between them must replace the key under the same name.
func TestAccIngestionKeyResource_scope(t *testing.T) {
	name := acctest.RandomWithPrefix("test-ingestionkey-scope")
	cluster := acctest.RandomWithPrefix("tf-acc-cluster")
	address := "groundcover_ingestionkey.test"

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheckIngestionKey(t)
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactoriesWithInCloudBackend(t),
		Steps: []resource.TestStep{
			{
				Config: testAccIngestionKeyResourceConfig_scope(name, cluster, `env = ""`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("cluster"), knownvalue.StringExact(cluster)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("env"), knownvalue.StringExact("")),
				},
			},
			{
				ResourceName:            address,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"key"},
				Config:                  testAccIngestionKeyResourceConfig_scope(name, cluster, `env = ""`),
			},
			{
				Config: testAccIngestionKeyResourceConfig_scope(name, cluster, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionReplace)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(address, tfjsonpath.New("cluster"), knownvalue.StringExact(cluster)),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("env"), knownvalue.Null()),
				},
			},
		},
	})
}

func testAccIngestionKeyResourceConfig_scope(name, cluster, env string) string {
	return fmt.Sprintf(`
resource "groundcover_ingestionkey" "test" {
  name    = %[1]q
  type    = "sensor"
  cluster = %[2]q
  %[3]s
}
`, name, cluster, env)
}

type ingestionKeyMockClient struct {
	ApiClient
	created     *models.CreateIngestionKeyRequest
	ignoreScope bool // answers like a backend that predates scoped keys
	listed      []*models.IngestionKeyResult
	deleted     []string
}

func (m *ingestionKeyMockClient) CreateIngestionKey(_ context.Context, req *models.CreateIngestionKeyRequest) (*models.IngestionKeyResult, error) {
	m.created = req
	result := &models.IngestionKeyResult{Name: *req.Name, Type: *req.Type, Key: "key", RemoteConfig: true}
	if !m.ignoreScope {
		result.Cluster, result.Env = req.Cluster, req.Env
	}
	return result, nil
}

func (m *ingestionKeyMockClient) ListIngestionKeys(_ context.Context, _ *models.ListIngestionKeysRequest) ([]*models.IngestionKeyResult, error) {
	return m.listed, nil
}

func (m *ingestionKeyMockClient) DeleteIngestionKey(_ context.Context, req *models.DeleteIngestionKeyRequest) error {
	m.deleted = append(m.deleted, *req.Name)
	return nil
}

func ingestionKeySchema(t *testing.T) schema.Schema {
	t.Helper()
	var resp fwresource.SchemaResponse
	NewIngestionKeyResource().Schema(context.Background(), fwresource.SchemaRequest{}, &resp)
	return resp.Schema
}

// ingestionKeyRaw encodes a model the way the framework hands it to the resource as a plan, state or config.
func ingestionKeyRaw(t *testing.T, s schema.Schema, model ingestionKeyResourceModel) tftypes.Value {
	t.Helper()
	if model.Tags.IsNull() {
		model.Tags = types.ListNull(types.StringType)
	}
	state := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
	if diags := state.Set(context.Background(), model); diags.HasError() {
		t.Fatalf("encode model: %v", diags)
	}
	return state.Raw
}

func ingestionKeyModel(cluster, env types.String) ingestionKeyResourceModel {
	return ingestionKeyResourceModel{
		Name:         types.StringValue("key"),
		Type:         types.StringValue("sensor"),
		RemoteConfig: types.BoolValue(true),
		Cluster:      cluster,
		Env:          env,
		Tags:         types.ListNull(types.StringType),
	}
}

// An omitted env allows every env, while "" limits the key to clusters installed without one, so the two must stay
// apart on the way to the API and on the way back.
func TestIngestionKeyScopeKeepsAnEmptyEnvApartFromAnOmittedOne(t *testing.T) {
	ctx := context.Background()
	s := ingestionKeySchema(t)

	for name, scope := range map[string]struct{ cluster, env types.String }{
		"no scope":                     {types.StringNull(), types.StringNull()},
		"cluster only":                 {types.StringValue("a"), types.StringNull()},
		"cluster and the empty env":    {types.StringValue("a"), types.StringValue("")},
		"cluster and a named env":      {types.StringValue("a"), types.StringValue("prod")},
		"the empty env in any cluster": {types.StringNull(), types.StringValue("")},
	} {
		t.Run(name, func(t *testing.T) {
			client := &ingestionKeyMockClient{}
			r := &ingestionKeyResource{client: client}

			resp := fwresource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
			r.Create(ctx, fwresource.CreateRequest{Plan: tfsdk.Plan{Schema: s, Raw: ingestionKeyRaw(t, s, ingestionKeyModel(scope.cluster, scope.env))}}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("Create: %v", resp.Diagnostics)
			}

			if got, want := client.created.Cluster, scope.cluster.ValueString(); got != want {
				t.Errorf("sent cluster %q, want %q", got, want)
			}
			if got := types.StringPointerValue(client.created.Env); !got.Equal(scope.env) {
				t.Errorf("sent env %v, want %v", got, scope.env)
			}

			var created ingestionKeyResourceModel
			resp.Diagnostics.Append(resp.State.Get(ctx, &created)...)
			if !created.Cluster.Equal(scope.cluster) || !created.Env.Equal(scope.env) {
				t.Errorf("state after create has cluster %v and env %v, want %v and %v", created.Cluster, created.Env, scope.cluster, scope.env)
			}

			client.listed = []*models.IngestionKeyResult{{Name: "key", Type: "sensor", Key: "key", RemoteConfig: true,
				Cluster: client.created.Cluster, Env: client.created.Env}}
			readResp := fwresource.ReadResponse{State: resp.State}
			r.Read(ctx, fwresource.ReadRequest{State: resp.State}, &readResp)
			var read ingestionKeyResourceModel
			readResp.Diagnostics.Append(readResp.State.Get(ctx, &read)...)
			if readResp.Diagnostics.HasError() {
				t.Fatalf("Read: %v", readResp.Diagnostics)
			}
			if !read.Cluster.Equal(scope.cluster) || !read.Env.Equal(scope.env) {
				t.Errorf("state after refresh has cluster %v and env %v, want %v and %v", read.Cluster, read.Env, scope.cluster, scope.env)
			}
		})
	}
}

func TestIngestionKeyRefreshPicksUpAScopeChangedOutsideTerraform(t *testing.T) {
	ctx := context.Background()
	s := ingestionKeySchema(t)

	type scope struct{ cluster, env types.String }
	for name, tc := range map[string]struct{ before, after scope }{
		"re-scoped":  {scope{types.StringValue("a"), types.StringValue("prod")}, scope{types.StringValue("b"), types.StringValue("")}},
		"unscoped":   {scope{types.StringValue("a"), types.StringValue("prod")}, scope{types.StringNull(), types.StringNull()}},
		"now scoped": {scope{types.StringNull(), types.StringNull()}, scope{types.StringValue("a"), types.StringValue("prod")}},
	} {
		t.Run(name, func(t *testing.T) {
			client := &ingestionKeyMockClient{listed: []*models.IngestionKeyResult{{Name: "key", Type: "sensor", Key: "key",
				RemoteConfig: true, Cluster: tc.after.cluster.ValueString(), Env: tc.after.env.ValueStringPointer()}}}
			r := &ingestionKeyResource{client: client}

			state := tfsdk.State{Schema: s, Raw: ingestionKeyRaw(t, s, ingestionKeyModel(tc.before.cluster, tc.before.env))}
			readResp := fwresource.ReadResponse{State: state}
			r.Read(ctx, fwresource.ReadRequest{State: state}, &readResp)
			var read ingestionKeyResourceModel
			readResp.Diagnostics.Append(readResp.State.Get(ctx, &read)...)
			if readResp.Diagnostics.HasError() {
				t.Fatalf("Read: %v", readResp.Diagnostics)
			}
			if !read.Cluster.Equal(tc.after.cluster) || !read.Env.Equal(tc.after.env) {
				t.Errorf("state after refresh has cluster %v and env %v, want %v and %v", read.Cluster, read.Env, tc.after.cluster, tc.after.env)
			}
		})
	}
}

func TestIngestionKeyCreatedWithoutItsScopeIsDeleted(t *testing.T) {
	ctx := context.Background()
	s := ingestionKeySchema(t)
	client := &ingestionKeyMockClient{ignoreScope: true}
	r := &ingestionKeyResource{client: client}

	resp := fwresource.CreateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
	r.Create(ctx, fwresource.CreateRequest{Plan: tfsdk.Plan{Schema: s,
		Raw: ingestionKeyRaw(t, s, ingestionKeyModel(types.StringNull(), types.StringValue("")))}}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Create succeeded for a key the backend created without its env")
	}
	if len(client.deleted) != 1 || client.deleted[0] != "key" {
		t.Fatalf("deleted %v, want the created key", client.deleted)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("the deleted key was saved in state")
	}
}

func TestIngestionKeyScopeRequiresRemoteConfig(t *testing.T) {
	ctx := context.Background()
	s := ingestionKeySchema(t)

	for name, test := range map[string]struct {
		keyType      string
		remoteConfig types.Bool
		cluster, env types.String
		wantErr      bool
	}{
		"sensor key by default":          {"sensor", types.BoolNull(), types.StringValue("a"), types.StringNull(), false},
		"remote config set":              {"rum", types.BoolValue(true), types.StringNull(), types.StringValue(""), false},
		"remote config disabled":         {"sensor", types.BoolValue(false), types.StringValue("a"), types.StringNull(), true},
		"the empty env without it":       {"sensor", types.BoolValue(false), types.StringNull(), types.StringValue(""), true},
		"type without remote config":     {"thirdParty", types.BoolNull(), types.StringValue("a"), types.StringNull(), true},
		"no scope without remote config": {"rum", types.BoolNull(), types.StringNull(), types.StringNull(), false},
		"remote config not yet known":    {"rum", types.BoolUnknown(), types.StringValue("a"), types.StringNull(), false},
	} {
		t.Run(name, func(t *testing.T) {
			model := ingestionKeyModel(test.cluster, test.env)
			model.Type, model.RemoteConfig = types.StringValue(test.keyType), test.remoteConfig

			var resp fwresource.ValidateConfigResponse
			(&ingestionKeyResource{}).ValidateConfig(ctx, fwresource.ValidateConfigRequest{Config: tfsdk.Config{Schema: s, Raw: ingestionKeyRaw(t, s, model)}}, &resp)
			if resp.Diagnostics.HasError() != test.wantErr {
				t.Fatalf("diagnostics %v, want error: %v", resp.Diagnostics, test.wantErr)
			}
		})
	}
}

func TestIngestionKeyScopeValues(t *testing.T) {
	ctx := context.Background()
	s := ingestionKeySchema(t)

	for _, test := range []struct {
		attribute, value string
		wantErr          bool
	}{
		{"cluster", "a", false},
		{"cluster", "", true},
		{"cluster", "*", true},
		{"env", "", false},
		{"env", "prod", false},
		{"env", "*", true},
		{"env", strings.Repeat("e", ingestionKeyScopeMaxLength+1), true},
	} {
		var diagsHaveError bool
		for _, v := range s.Attributes[test.attribute].(schema.StringAttribute).Validators {
			var resp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(test.value)}, &resp)
			diagsHaveError = diagsHaveError || resp.Diagnostics.HasError()
		}
		if diagsHaveError != test.wantErr {
			t.Errorf("%s = %q: error %v, want %v", test.attribute, test.value, diagsHaveError, test.wantErr)
		}
	}
}
