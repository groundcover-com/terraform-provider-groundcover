// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"os"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccSecretResource(t *testing.T) {
	name := acctest.RandomWithPrefix("test-secret")
	updatedName := acctest.RandomWithPrefix("test-secret-updated")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccSecretResourceConfig(name, "api_key", "test-secret-content"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_secret.test", "name", name),
					resource.TestCheckResourceAttr("groundcover_secret.test", "type", "api_key"),
					resource.TestCheckResourceAttrSet("groundcover_secret.test", "id"),
					resource.TestCheckResourceAttrSet("groundcover_secret.test", "content_hash"),
				),
			},
			// ImportState testing - content is write-only and not returned on import
			{
				ResourceName:            "groundcover_secret.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"content"}, // content is write-only
			},
			// Update and Read testing
			{
				Config: testAccSecretResourceConfig(updatedName, "api_key", "updated-secret-content"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_secret.test", "name", updatedName),
					resource.TestCheckResourceAttr("groundcover_secret.test", "type", "api_key"),
					resource.TestCheckResourceAttrSet("groundcover_secret.test", "content_hash"),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func TestAccSecretResource_contentHashChanges(t *testing.T) {
	name := acctest.RandomWithPrefix("test-secret-hash")
	updatedName := acctest.RandomWithPrefix("test-secret-hash-updated")
	var firstHash, secondHash string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with initial content
			{
				Config: testAccSecretResourceConfig(name, "api_key", "initial-content"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_secret.test", "name", name),
					resource.TestCheckResourceAttrSet("groundcover_secret.test", "content_hash"),
					// Store the first hash
					resource.TestCheckResourceAttrWith("groundcover_secret.test", "content_hash", func(value string) error {
						firstHash = value
						return nil
					}),
				),
			},
			// Update with different content AND name - hash should change
			// Note: We also change name because content is write-only and Terraform won't detect changes to it alone
			{
				Config: testAccSecretResourceConfig(updatedName, "api_key", "different-content"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_secret.test", "name", updatedName),
					resource.TestCheckResourceAttrSet("groundcover_secret.test", "content_hash"),
					// Verify the hash changed
					resource.TestCheckResourceAttrWith("groundcover_secret.test", "content_hash", func(value string) error {
						secondHash = value
						if firstHash == secondHash {
							return fmt.Errorf("content_hash should change when content changes, but both are: %s", firstHash)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestAccSecretResource_disappears(t *testing.T) {
	name := acctest.RandomWithPrefix("test-secret-disappears")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSecretResourceConfig(name, "api_key", "test-content"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_secret.test", "name", name),
					resource.TestCheckResourceAttrSet("groundcover_secret.test", "id"),
					testAccCheckSecretResourceDisappears("groundcover_secret.test"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestSecretTypeValues(t *testing.T) {
	var resp fwresource.SchemaResponse
	NewSecretResource().Schema(context.Background(), fwresource.SchemaRequest{}, &resp)
	validators := resp.Schema.Attributes["type"].(schema.StringAttribute).Validators

	for value, wantErr := range map[string]bool{
		"api_key":      false,
		"password":     false,
		"basic_auth":   false,
		"llm-provider": false,
		"llm_provider": true,
		"":             true,
	} {
		var diagsHaveError bool
		for _, v := range validators {
			var resp validator.StringResponse
			v.ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(value)}, &resp)
			diagsHaveError = diagsHaveError || resp.Diagnostics.HasError()
		}
		if diagsHaveError != wantErr {
			t.Errorf("type = %q: error %v, want %v", value, diagsHaveError, wantErr)
		}
	}
}

func testAccCheckSecretResourceDisappears(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No Secret ID is set")
		}

		ctx := context.Background()

		apiKey := os.Getenv("GROUNDCOVER_API_KEY")
		apiURL := os.Getenv("GROUNDCOVER_API_URL")
		if apiURL == "" {
			apiURL = "https://api.groundcover.io"
		}
		backendID := os.Getenv("GROUNDCOVER_BACKEND_ID")

		client, err := NewSdkClientWrapper(ctx, apiURL, apiKey, backendID)
		if err != nil {
			return fmt.Errorf("Failed to create client: %v", err)
		}

		// Delete the secret outside of Terraform
		err = client.DeleteSecret(ctx, rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("Failed to delete secret %s: %v", rs.Primary.ID, err)
		}

		return nil
	}
}

func testAccSecretResourceConfig(name, secretType, content string) string {
	return fmt.Sprintf(`
resource "groundcover_secret" "test" {
  name    = %[1]q
  type    = %[2]q
  content = %[3]q
}
`, name, secretType, content)
}
