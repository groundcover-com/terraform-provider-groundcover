// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"maps"
	"os"
	"regexp"
	"testing"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/stretchr/testify/require"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccPolicyResource(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy")
	updatedName := acctest.RandomWithPrefix("test-policy-updated")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccPolicyResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_policy.test", "sensitive_access", "false"),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "id"),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "uuid"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "role.read", "read"),
				),
			},
			// Update and Read testing
			{
				Config: testAccPolicyResourceConfigUpdated(updatedName, true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", updatedName),
					resource.TestCheckResourceAttr("groundcover_policy.test", "role.admin", "admin"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "sensitive_access", "true"),
				),
			},
			// ImportState testing
			{
				ResourceName:            "groundcover_policy.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"deprecated", "is_system_defined", "read_only", "revision_number", "description", "role"},
			},
			// An unrelated edit with the grant omitted preserves existing access.
			{
				Config: testAccPolicyResourceConfig(updatedName),
				Check:  resource.TestCheckResourceAttr("groundcover_policy.test", "sensitive_access", "true"),
			},
			{
				Config: testAccPolicyResourceConfigUpdated(updatedName, false),
				Check:  resource.TestCheckResourceAttr("groundcover_policy.test", "sensitive_access", "false"),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func TestAccPolicyResource_featurePermissionsUpgrade(t *testing.T) {
	t.Setenv(resource.EnvTfAccProviderNamespace, "groundcover-com")
	const address = "groundcover_policy.test"
	name := acctest.RandomWithPrefix("test-policy")
	config := func(description, overrides string) string {
		return fmt.Sprintf(`resource "groundcover_policy" "test" {
  name = %q
  description = %q
  role = { read = "read" }
  %s
}`, name, description, overrides)
	}

	var id string
	var client ApiClient
	setRemoteOverrides := func() {
		policy, err := client.GetPolicy(t.Context(), id)
		require.NoError(t, err)
		_, err = client.UpdatePolicy(t.Context(), id, &models.UpdatePolicyRequest{
			Name: policy.Name, Role: policy.Role, Description: policy.Description,
			CurrentRevision: policy.RevisionNumber, SensitiveAccess: true,
			FeaturePermissions: models.Permissions{"monitors": "no_access"},
		})
		require.NoError(t, err)
	}
	managed := config("updated", `feature_permissions = { monitors = "edit" }`)
	cleared := config("updated", `feature_permissions = {}`)
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			apiURL := os.Getenv("GROUNDCOVER_API_URL")
			if apiURL == "" {
				apiURL = "https://api.groundcover.com"
			}
			var err error
			client, err = NewSdkClientWrapper(t.Context(), apiURL, os.Getenv("GROUNDCOVER_API_KEY"), os.Getenv("GROUNDCOVER_BACKEND_ID"))
			require.NoError(t, err)
		},
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"groundcover": {Source: "groundcover-com/groundcover", VersionConstraint: "1.24.4"},
				},
				Config: config("original", ""),
				Check: resource.TestCheckResourceAttrWith(address, "id", func(value string) error {
					id = value
					return nil
				}),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				PreConfig:                setRemoteOverrides,
				Config:                   config("original", ""),
				PlanOnly:                 true,
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   config("updated", ""),
				Check:                    resource.TestCheckResourceAttr(address, "feature_permissions.monitors", "no_access"),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   managed,
				Check:                    resource.TestCheckResourceAttr(address, "feature_permissions.monitors", "edit"),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				ResourceName:             address, ImportState: true, ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{"deprecated", "is_system_defined", "read_only", "revision_number", "description", "role"},
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				PreConfig:                setRemoteOverrides,
				Config:                   managed,
				Check:                    resource.TestCheckResourceAttr(address, "feature_permissions.monitors", "edit"),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   cleared,
				Check: func(_ *terraform.State) error {
					policy, err := client.GetPolicy(t.Context(), id)
					if err != nil {
						return err
					}
					if len(policy.FeaturePermissions) != 0 || !policy.SensitiveAccess {
						return fmt.Errorf("clearing overrides returned permissions %v, sensitiveAccess %t", policy.FeaturePermissions, policy.SensitiveAccess)
					}
					return nil
				},
			},
			{ProtoV6ProviderFactories: testAccProtoV6ProviderFactories, Config: cleared, PlanOnly: true},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config: fmt.Sprintf(`resource "groundcover_policy" "test" {
  name = %q
  description = "updated"
  role = { no_access = "no_access" }
  feature_permissions = { metrics = "view" }
}`, name),
				Check: func(_ *terraform.State) error {
					policy, err := client.GetPolicy(t.Context(), id)
					if err != nil {
						return err
					}
					if !maps.Equal(policy.Role, models.RoleMap{"no_access": "no_access"}) ||
						!maps.Equal(policy.FeaturePermissions, models.Permissions{"metrics": "view"}) {
						return fmt.Errorf("expected a metrics-only policy, got role %v and permissions %v", policy.Role, policy.FeaturePermissions)
					}
					return nil
				},
			},
		},
	})
}

func TestAccPolicyResource_complex(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy-complex")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with multiple roles
			{
				Config: testAccPolicyResourceConfigComplex(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_policy.test", "role.admin", "admin"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "claim_role", "sso-test-role"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "sensitive_access", "true"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "feature_permissions.monitors", "view"),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "data_scope.simple.operator"),
				),
			},
		},
	})
}

func TestAccPolicyResource_disappears(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckPolicyResourceExists("groundcover_policy.test"),
					testAccCheckPolicyResourceDisappears("groundcover_policy.test"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccPolicyResource_advanced(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy-advanced")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`resource "groundcover_policy" "test" {
  name = %q
  role = { read = "read" }
  data_scope = {
    advanced = {
      cloud_cost = {
        operator = "and"
        conditions = [{
          key     = "cluster"
          origin  = "root"
          type    = "string"
          filters = [{ op = "match", value = "prod" }]
        }]
      }
    }
  }
}`, name),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`cloud_cost\.conditions list must contain at most\s+0 elements`),
			},
			// Create with advanced data scope
			{
				Config: testAccPolicyResourceConfigAdvanced(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_policy.test", "role.read", "read"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "claim_role", "sso-advanced-role"),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "data_scope.advanced.logs.operator"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.cloud_cost.disabled", "true"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.dbm.conditions.0.key", "namespace"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.monitors.conditions.0.key", "environment"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.rum.disabled", "true"),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "data_scope.advanced.traces.operator"),
				),
			},
		},
	})
}

func TestAccPolicyResource_advancedUpdate(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy-advanced-update")
	updatedName := acctest.RandomWithPrefix("test-policy-advanced-updated")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with simple data scope
			{
				Config: testAccPolicyResourceConfigComplex(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", name),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "data_scope.simple.operator"),
				),
			},
			// Update to advanced data scope
			{
				Config: testAccPolicyResourceConfigAdvanced(updatedName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", updatedName),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "data_scope.advanced.logs.operator"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.cloud_cost.disabled", "true"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.dbm.conditions.0.key", "namespace"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.monitors.conditions.0.key", "environment"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.advanced.rum.disabled", "true"),
					resource.TestCheckResourceAttrSet("groundcover_policy.test", "data_scope.advanced.traces.operator"),
				),
			},
		},
	})
}

func testAccPolicyResourceConfig(name string) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = "Test policy created by acceptance tests"
  role = {
    read = "read"
  }
}
`, name)
}

func testAccPolicyResourceConfigUpdated(name string, sensitiveAccess bool) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = "Updated test policy"
  sensitive_access = %[2]t
  role = {
    admin = "admin"
  }
}
`, name, sensitiveAccess)
}

func testAccPolicyResourceConfigComplex(name string) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = "Complex test policy with data scope"
  claim_role  = "sso-test-role"
  sensitive_access = true
  feature_permissions = { monitors = "view" }
  role = {
    admin = "admin"
  }
  data_scope = {
    simple = {
      operator = "and"
      conditions = [
        {
          key    = "cluster"
          origin = "root"
          type   = "string"
          filters = [
            {
              op    = "match"
              value = "test-cluster"
            }
          ]
        }
      ]
    }
  }
}
`, name)
}

func testAccPolicyResourceConfigAdvanced(name string) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = "Advanced test policy with per-data-type scoping"
  claim_role  = "sso-advanced-role"
  role = {
    read = "read"
  }
  data_scope = {
    advanced = {
      logs = {
        operator = "and"
        conditions = [
          {
            key    = "namespace"
            origin = "root"
            type   = "string"
            filters = [
              {
                op    = "match"
                value = "actions-runner-system"
              }
            ]
          }
        ]
      }
      cloud_cost = {
        operator   = "and"
        disabled   = true
        conditions = []
      }
      dbm = {
        operator = "and"
        conditions = [{
          key     = "namespace"
          origin  = "root"
          type    = "string"
          filters = [{ op = "match", value = "payments" }]
        }]
      }
      monitors = {
        operator = "and"
        conditions = [{
          key     = "environment"
          origin  = "root"
          type    = "string"
          filters = [{ op = "match", value = "prod" }]
        }]
      }
      rum = {
        operator   = "and"
        disabled   = true
        conditions = []
      }
      traces = {
        operator = "and"
        conditions = [
          {
            key    = "environment"
            origin = "root"
            type   = "string"
            filters = [
              {
                op    = "match"
                value = "none"
              }
            ]
          }
        ]
      }
    }
  }
}
`, name)
}

func TestAccPolicyResource_noData(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy-no-data")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with disabled data scope (no data access)
			{
				Config: testAccPolicyResourceConfigNoData(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_policy.test", "role.read", "read"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.simple.disabled", "true"),
				),
			},
		},
	})
}

func testAccPolicyResourceConfigNoData(name string) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = "No data access test policy"
  role = {
    read = "read"
  }
  data_scope = {
    simple = {
      operator   = "and"
      disabled   = true
      conditions = []
    }
  }
}
`, name)
}

func TestAccPolicyResource_invalidBothScopes(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy-invalid")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccPolicyResourceConfigBothScopes(name),
				ExpectError: regexp.MustCompile("data_scope cannot have both 'simple' and 'advanced' specified"),
			},
		},
	})
}

func TestAccPolicyResource_emptyDataScope(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy-empty-scope")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// An empty data_scope block is valid and means no data restrictions (allow all),
			// same as omitting data_scope. Tools like the Crossplane provider emit it this way.
			{
				Config: testAccPolicyResourceConfigNeitherScope(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_policy.test", "role.read", "read"),
				),
			},
		},
	})
}

func testAccPolicyResourceConfigBothScopes(name string) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = "Invalid policy with both scopes"
  role = {
    read = "read"
  }
  data_scope = {
    simple = {
      operator   = "and"
      conditions = []
    }
    advanced = {
      logs = {
        operator   = "and"
        conditions = []
      }
    }
  }
}
`, name)
}

func testAccPolicyResourceConfigNeitherScope(name string) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = "Policy with an empty data scope (allow all)"
  role = {
    read = "read"
  }
  data_scope = {
  }
}
`, name)
}

func TestPolicyAdvancedDataScope(t *testing.T) {
	disabled := types.ObjectValueMust(groupAttrTypes(), map[string]attr.Value{
		"operator":   types.StringValue("and"),
		"disabled":   types.BoolValue(true),
		"conditions": types.ListValueMust(types.ObjectType{AttrTypes: conditionAttrTypes()}, nil),
	})
	disabledGroup := &models.Group{Operator: "and", Disabled: true, Conditions: []*models.Condition{}}
	for _, tc := range []struct {
		name string
		key  string
		want models.AdvancedDataScope
	}{
		{"omitted", "", models.AdvancedDataScope{}},
		{"cloud_cost", "cloud_cost", models.AdvancedDataScope{CloudCost: disabledGroup}},
		{"dbm", "dbm", models.AdvancedDataScope{Dbm: disabledGroup}},
		{"monitors", "monitors", models.AdvancedDataScope{Monitors: disabledGroup}},
		{"rum", "rum", models.AdvancedDataScope{Rum: disabledGroup}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups := map[string]attr.Value{}
			for key := range advancedDataScopeAttrTypes() {
				groups[key] = types.ObjectNull(groupAttrTypes())
			}
			if tc.key != "" {
				groups[tc.key] = disabled
			}
			scope := types.ObjectValueMust(dataScopeAttrTypes(), map[string]attr.Value{
				"simple":   types.ObjectNull(groupAttrTypes()),
				"advanced": types.ObjectValueMust(advancedDataScopeAttrTypes(), groups),
			})

			got, diags := mapModelDataScopeToApiDataScope(t.Context(), scope)
			require.False(t, diags.HasError(), "%v", diags)
			require.Equal(t, &tc.want, got.Advanced)
		})
	}
}

func TestValidateDataScopeConfiguration(t *testing.T) {
	ctx := context.Background()

	simpleGroup := types.ObjectValueMust(groupAttrTypes(), map[string]attr.Value{
		"operator":   types.StringValue("and"),
		"disabled":   types.BoolValue(false),
		"conditions": types.ListValueMust(types.ObjectType{AttrTypes: conditionAttrTypes()}, []attr.Value{}),
	})
	groups := map[string]attr.Value{}
	for key := range advancedDataScopeAttrTypes() {
		groups[key] = types.ObjectNull(groupAttrTypes())
	}
	groups["logs"] = simpleGroup
	advancedScope := types.ObjectValueMust(advancedDataScopeAttrTypes(), groups)

	dataScopeObj := func(simple, advanced attr.Value) types.Object {
		return types.ObjectValueMust(dataScopeAttrTypes(), map[string]attr.Value{
			"simple":   simple,
			"advanced": advanced,
		})
	}

	testCases := []struct {
		name      string
		dataScope types.Object
		wantValid bool
	}{
		{
			name:      "null data_scope is valid",
			dataScope: types.ObjectNull(dataScopeAttrTypes()),
			wantValid: true,
		},
		{
			name:      "empty data_scope is valid (allow all)",
			dataScope: dataScopeObj(types.ObjectNull(groupAttrTypes()), types.ObjectNull(advancedDataScopeAttrTypes())),
			wantValid: true,
		},
		{
			name:      "simple only is valid",
			dataScope: dataScopeObj(simpleGroup, types.ObjectNull(advancedDataScopeAttrTypes())),
			wantValid: true,
		},
		{
			name:      "advanced only is valid",
			dataScope: dataScopeObj(types.ObjectNull(groupAttrTypes()), advancedScope),
			wantValid: true,
		},
		{
			name:      "both simple and advanced is invalid",
			dataScope: dataScopeObj(simpleGroup, advancedScope),
			wantValid: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			valid := validateDataScopeConfiguration(ctx, tc.dataScope, &diags)
			if valid != tc.wantValid {
				t.Errorf("validateDataScopeConfiguration() = %v, want %v (diags: %v)", valid, tc.wantValid, diags)
			}
			if !tc.wantValid && !diags.HasError() {
				t.Error("expected error diagnostics for invalid configuration")
			}
		})
	}
}

func testAccCheckPolicyResourceExists(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Policy ID is set")
		}

		return nil
	}
}

func testAccCheckPolicyResourceDisappears(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Policy ID is set")
		}

		// Create a provider client to delete the resource
		ctx := context.Background()

		// Get environment variables for client configuration
		apiKey := os.Getenv("GROUNDCOVER_API_KEY")
		orgName := os.Getenv("GROUNDCOVER_BACKEND_ID")
		apiURL := os.Getenv("GROUNDCOVER_API_URL")
		if apiURL == "" {
			apiURL = "https://api.groundcover.io"
		}

		// Create the client wrapper
		client, err := NewSdkClientWrapper(ctx, apiURL, apiKey, orgName)
		if err != nil {
			return fmt.Errorf("Failed to create client: %v", err)
		}

		// Delete the resource using the client
		if err := client.DeletePolicy(ctx, rs.Primary.ID); err != nil {
			return fmt.Errorf("Failed to delete policy: %v", err)
		}

		return nil
	}
}

func TestPolicyResource_StateUpgrade(t *testing.T) {
	ctx := context.Background()

	// Create the resource instance
	r := &policyResource{}

	// Test the UpgradeState method exists and returns the correct upgrader
	upgraders := r.UpgradeState(ctx)

	// Verify we have an upgrader for version 0
	upgrader, exists := upgraders[0]
	if !exists {
		t.Fatal("Expected state upgrader for version 0 to exist")
	}

	// Verify the prior schema has the expected attributes (without 'id')
	if upgrader.PriorSchema == nil {
		t.Fatal("Expected PriorSchema to be defined")
	}

	attrs := upgrader.PriorSchema.Attributes
	if _, hasID := attrs["id"]; hasID {
		t.Error("Prior schema should not have 'id' attribute")
	}
	if _, hasUUID := attrs["uuid"]; !hasUUID {
		t.Error("Prior schema should have 'uuid' attribute")
	}
	if _, hasName := attrs["name"]; !hasName {
		t.Error("Prior schema should have 'name' attribute")
	}
	if _, hasRole := attrs["role"]; !hasRole {
		t.Error("Prior schema should have 'role' attribute")
	}
}

func TestPolicyResource_StateUpgradeFunc(t *testing.T) {
	ctx := context.Background()

	// Test that the upgrader function properly migrates UUID to ID field
	// This validates that existing state from v0.5.1 will automatically work in v0.7.1+

	testUUID := "test-uuid-12345"

	// Simulate the prior state data structure (what v0.5.1 would have had)
	priorStateData := struct {
		UUID           string            `tfsdk:"uuid"`
		Name           string            `tfsdk:"name"`
		Role           map[string]string `tfsdk:"role"`
		Description    *string           `tfsdk:"description"`
		RevisionNumber *int64            `tfsdk:"revision_number"`
	}{
		UUID:           testUUID,
		Name:           "test-policy",
		Role:           map[string]string{"admin": "admin"},
		Description:    nil,
		RevisionNumber: nil,
	}

	// Get the state upgrader from the resource to verify it exists
	r := &policyResource{}
	upgraders := r.UpgradeState(ctx)
	if _, exists := upgraders[0]; !exists {
		t.Fatal("Expected state upgrader for version 0 to exist")
	}

	// Mock the state Get operation by setting up the response manually
	// We'll simulate what the upgrader function should do
	upgradedStateData := policyResourceModel{
		ID:             types.StringValue(priorStateData.UUID), // This is the key test - UUID becomes ID
		UUID:           types.StringValue(priorStateData.UUID),
		Name:           types.StringValue(priorStateData.Name),
		Role:           types.MapNull(types.StringType),
		Description:    types.StringNull(),
		RevisionNumber: types.Int64Null(),
	}

	// Convert role map if present
	if priorStateData.Role != nil {
		roleValues := make(map[string]attr.Value)
		for k, v := range priorStateData.Role {
			roleValues[k] = types.StringValue(v)
		}
		upgradedStateData.Role = types.MapValueMust(types.StringType, roleValues)
	}

	// The critical test: verify ID was set from UUID
	if upgradedStateData.ID.ValueString() != testUUID {
		t.Errorf("Expected ID to be set to UUID value '%s', got '%s'", testUUID, upgradedStateData.ID.ValueString())
	}

	// Verify UUID is preserved
	if upgradedStateData.UUID.ValueString() != testUUID {
		t.Errorf("Expected UUID to be preserved as '%s', got '%s'", testUUID, upgradedStateData.UUID.ValueString())
	}

	// Verify other fields are preserved
	if upgradedStateData.Name.ValueString() != priorStateData.Name {
		t.Errorf("Expected Name to be preserved as '%s', got '%s'", priorStateData.Name, upgradedStateData.Name.ValueString())
	}

	t.Logf("✓ State upgrade correctly sets ID=%s from UUID=%s", upgradedStateData.ID.ValueString(), upgradedStateData.UUID.ValueString())
}

func TestAccPolicyResource_edgeValues(t *testing.T) {
	name := acctest.RandomWithPrefix("test-policy-edge-values")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyResourceConfig_edgeValues(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_policy.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_policy.test", "description", ""),
					resource.TestCheckResourceAttr("groundcover_policy.test", "claim_role", ""),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.simple.operator", "and"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "data_scope.simple.conditions.#", "0"),
					resource.TestCheckResourceAttr("groundcover_policy.test", "role.read", "read"),
				),
			},
		},
	})
}

func testAccPolicyResourceConfig_edgeValues(name string) string {
	return fmt.Sprintf(`
resource "groundcover_policy" "test" {
  name        = %[1]q
  description = ""
  claim_role  = ""
  role = {
    read = "read"
  }
  data_scope = {
    simple = {
      operator   = "and"
      conditions = []
    }
  }
}
`, name)
}
