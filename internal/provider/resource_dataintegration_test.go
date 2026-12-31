// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/require"
)

func TestAccDataIntegrationResource(t *testing.T) {
	name := acctest.RandomWithPrefix("test-cloudwatch")
	updatedName := acctest.RandomWithPrefix("test-cloudwatch-updated")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccDataIntegrationResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_dataintegration.test", "type", "cloudwatch"),
					resource.TestCheckResourceAttr("groundcover_dataintegration.test", "is_paused", "false"),
					resource.TestCheckResourceAttrSet("groundcover_dataintegration.test", "id"),
					resource.TestCheckResourceAttrSet("groundcover_dataintegration.test", "config"),
					resource.TestCheckResourceAttrSet("groundcover_dataintegration.test", "updated_at"),
					resource.TestCheckResourceAttrSet("groundcover_dataintegration.test", "updated_by"),
					// Check that config contains expected JSON elements
					resource.TestMatchResourceAttr("groundcover_dataintegration.test", "config", regexp.MustCompile("stsRegion")),
					resource.TestMatchResourceAttr("groundcover_dataintegration.test", "config", regexp.MustCompile("us-east-1")),
				),
			},
			// ImportState testing
			{
				ResourceName:      "groundcover_dataintegration.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: testAccDataIntegrationImportStateIdFunc,
			},
			// Update and Read testing
			{
				Config: testAccDataIntegrationResourceConfigUpdated(updatedName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("groundcover_dataintegration.test", "type", "cloudwatch"),
					resource.TestCheckResourceAttr("groundcover_dataintegration.test", "is_paused", "true"),
					resource.TestCheckResourceAttrSet("groundcover_dataintegration.test", "id"),
					resource.TestCheckResourceAttrSet("groundcover_dataintegration.test", "updated_at"),
					resource.TestCheckResourceAttrSet("groundcover_dataintegration.test", "updated_by"),
					// Check that config contains updated elements
					resource.TestMatchResourceAttr("groundcover_dataintegration.test", "config", regexp.MustCompile("us-west-2")),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func TestAccDataIntegrationResource_disappears(t *testing.T) {
	name := acctest.RandomWithPrefix("test-cloudwatch")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccDataIntegrationResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckDataIntegrationResourceExists("groundcover_dataintegration.test"),
					testAccCheckDataIntegrationResourceDisappears("groundcover_dataintegration.test"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// The credentials must reach neither the state nor a plan, whatever the API returns for them.
func TestAccDataIntegrationResource_credentials(t *testing.T) {
	name := acctest.RandomWithPrefix("test-prometheus")
	const resourceName = "groundcover_dataintegration.test"
	withoutPassword := func(host string) resource.TestCheckFunc {
		return resource.TestCheckResourceAttr(resourceName, "config", fmt.Sprintf(
			`{"authentication":{"basicAuth":{"username":"user"}},"enabled":true,"name":%q,"scheme":"https","scrapeInterval":60000000000,"staticTargets":[%q],"version":1}`, name, host))
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_11_0)},
		// The framework also checks that nothing is left to change after each step.
		Steps: []resource.TestStep{
			{
				Config: testAccDataIntegrationResourceConfigCredentials(name, "one.example.com", "first", 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					withoutPassword("one.example.com"),
					resource.TestCheckNoResourceAttr(resourceName, "credentials.%"),
				),
			},
			{
				Config: testAccDataIntegrationResourceConfigCredentials(name, "one.example.com", "second", 2),
				Check:  withoutPassword("one.example.com"),
			},
			{
				// Another server needs the password again, which every update sends.
				Config: testAccDataIntegrationResourceConfigCredentials(name, "two.example.com", "second", 2),
				Check:  withoutPassword("two.example.com"),
			},
		},
	})
}

func TestAddCredentials(t *testing.T) {
	const passwordPath = "authentication.basicAuth.password"
	for name, tc := range map[string]struct {
		config      string
		credentials map[string]string
		want        string
		wantErr     string
	}{
		"none":              {`{ "name": "db" }`, nil, `{ "name": "db" }`, ""},
		"beside a username": {`{"authentication":{"basicAuth":{"username":"u"}},"interval":9007199254740993}`, map[string]string{passwordPath: "p"}, `{"authentication":{"basicAuth":{"password":"p","username":"u"}},"interval":9007199254740993}`, ""},
		"in a new object":   {`{}`, map[string]string{passwordPath: "p", "tls.clientKey": "k"}, `{"authentication":{"basicAuth":{"password":"p"}},"tls":{"clientKey":"k"}}`, ""},
		"set twice":         {`{"authentication":{"basicAuth":{"password":"other"}}}`, map[string]string{passwordPath: "p"}, "", "is set in both"},
		"in a value":        {`{"authentication":"none"}`, map[string]string{passwordPath: "p"}, "", `"authentication" is not an object`},
		"config not JSON":   {`name: db`, map[string]string{passwordPath: "p"}, "", "must be a JSON object"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := addCredentials(tc.config, tc.credentials)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				require.NotContains(t, err.Error(), "other")
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestHideCredentials(t *testing.T) {
	const linked = "secretRef::store::linked-1"
	config := func(host, password string) string {
		if password != "" {
			password = fmt.Sprintf(`"password":%q,`, password)
		}
		return fmt.Sprintf(`{"authentication":{"basicAuth":{%s"username":"u"}},"host":%q}`, password, host)
	}
	written := strings.ReplaceAll(config("db", ""), ":", ": ") // as it was written, not as it is encoded
	sent := []string{"authentication.basicAuth.password"}
	for name, tc := range map[string]struct {
		returned, written string
		sent              []string
		want              string
	}{
		"credential returned as a reference": {config("db", linked), written, sent, written},
		"credential returned as it was sent": {config("db", "p"), written, sent, written},
		"another host":                       {config("other", linked), written, sent, config("other", "")},
		"only a credential in its object":    {`{"tls":{"clientKey":"k"}}`, `{}`, []string{"tls.clientKey"}, `{}`},

		"password typed in config":                  {config("db", linked), config("db", "p"), nil, config("db", "p")},
		"password typed in config and another host": {config("other", linked), config("db", "p"), nil, config("other", "p")},
		"reference typed in config":                 {config("db", "secretRef::store::1"), config("db", "secretRef::store::1"), nil, config("db", "secretRef::store::1")},
		"typed reference replaced by a password":    {config("db", linked), config("db", "secretRef::store::1"), nil, config("db", linked)},
		"password added outside of Terraform":       {config("db", linked), config("db", ""), nil, config("db", linked)},
		"import":                                    {config("db", linked), "", nil, config("db", linked)},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, hideCredentials(tc.returned, tc.written, tc.sent))
		})
	}
}

func testAccDataIntegrationResourceConfigCredentials(name, host, password string, version int) string {
	return fmt.Sprintf(`
resource "groundcover_dataintegration" "test" {
  type = "prometheusscrape"
  config = jsonencode({
    version        = 1
    enabled        = true
    name           = %q
    scheme         = "https"
    scrapeInterval = 60000000000
    staticTargets  = [%q]
    authentication = { basicAuth = { username = "user" } }
  })
  credentials         = { "authentication.basicAuth.password" = %q }
  credentials_version = %d
  is_paused           = true
}
`, name, host, password, version)
}

func testAccDataIntegrationResourceConfig(name string) string {
	return fmt.Sprintf(`
resource "groundcover_dataintegration" "test" {
  type = "cloudwatch"
  config = jsonencode({
	version = 1
	name = %[1]q
	exporters = ["prometheus"]
	scrapeInterval = "5m"
    stsRegion = "us-east-1"
    regions = ["us-east-1"]
    roleArn = "arn:aws:iam::123456789012:role/test-role"
    awsMetrics = [
      {
        namespace = "AWS/EC2"
        metrics = [
          {
            name = "CPUUtilization"
            statistics = ["Average"]
            period = 300
            length = 300
            nullAsZero = false
          }
        ]
      }
    ]
    apiConcurrencyLimits = {
      listMetrics = 3
      getMetricData = 5
      getMetricStatistics = 5
      listInventory = 10
    }
    withContextTagsOnInfoMetrics = false
    withInventoryDiscovery = false
  })
  is_paused = false
}
`, name)
}

func testAccDataIntegrationResourceConfigUpdated(name string) string {
	return fmt.Sprintf(`
resource "groundcover_dataintegration" "test" {
  type = "cloudwatch"
  config = jsonencode({
	version = 1
	name = %[1]q
	exporters = ["prometheus"]
	scrapeInterval = "5m"
    stsRegion = "us-east-1"
    regions = ["us-east-1", "us-west-2"]
    roleArn = "arn:aws:iam::123456789012:role/test-role-updated"
    awsMetrics = [
      {
        namespace = "AWS/EC2"
        metrics = [
          {
            name = "CPUUtilization"
            statistics = ["Average", "Maximum"]
            period = 300
            length = 300
            nullAsZero = false
          }
        ]
      }
    ]
    apiConcurrencyLimits = {
      listMetrics = 2
      getMetricData = 10
      getMetricStatistics = 10
      listInventory = 20
    }
    withContextTagsOnInfoMetrics = true
    withInventoryDiscovery = true
  })
  is_paused = true
}
`, name)
}

func testAccCheckDataIntegrationResourceExists(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No DataIntegration ID is set")
		}

		if rs.Primary.Attributes["type"] == "" {
			return fmt.Errorf("No DataIntegration type is set")
		}

		return nil
	}
}

func testAccCheckDataIntegrationResourceDisappears(n string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("Not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("No DataIntegration ID is set")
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

		// Get the type and ID from state
		integrationType := rs.Primary.Attributes["type"]
		integrationID := rs.Primary.ID

		// Get optional parameters from state
		var cluster *string
		if clusterVal := rs.Primary.Attributes["cluster"]; clusterVal != "" {
			cluster = &clusterVal
		}

		// Delete the resource using the client
		if err := client.DeleteDataIntegration(ctx, integrationType, integrationID, cluster); err != nil {
			return fmt.Errorf("Failed to delete DataIntegration: %v", err)
		}

		return nil
	}
}

func testAccDataIntegrationImportStateIdFunc(s *terraform.State) (string, error) {
	rs, ok := s.RootModule().Resources["groundcover_dataintegration.test"]
	if !ok {
		return "", fmt.Errorf("Not found: groundcover_dataintegration.test")
	}

	// Import format: "type:id"
	return fmt.Sprintf("%s:%s", rs.Primary.Attributes["type"], rs.Primary.ID), nil
}
