# groundcover Terraform Provider

Terraform provider for managing groundcover resources.

## Usage Examples

Basic usage examples can be found in the `examples/` directory:

*   **Policy Resource:** [`examples/resources/groundcover_policy/resource.tf`](./examples/resources/groundcover_policy/resource.tf)
    *   Demonstrates how to define a `groundcover_policy` resource, including roles, data scope, sensitive log attribute access, and feature permission overrides.
    *   The [advanced policy example](./examples/resources/groundcover_policy/resource_advanced.tf) shows how to disable Real User Monitoring (RUM) data access separately from other signals.
*   **ServiceAccount Resource:** [`examples/resources/groundcover_serviceaccount/resource.tf`](./examples/resources/groundcover_serviceaccount/resource.tf)
    *   Shows how to create and manage service accounts with associated policies.
*   **API Key Resource:** [`examples/resources/groundcover_apikey/resource.tf`](./examples/resources/groundcover_apikey/resource.tf)
    *   Illustrates API key creation and management for service accounts.
*   **Skill Resource:** [`examples/resources/groundcover_skill/resource.tf`](./examples/resources/groundcover_skill/resource.tf)
    *   Demonstrates how to manage an organizational Agent Skill using an admin service account.
*   **Monitor V2 Resource:** [`examples/resources/groundcover_monitor_v2/resource.tf`](./examples/resources/groundcover_monitor_v2/resource.tf)
    *   Provides typed monitor examples for GCQL, MetricsQL, raw SQL, custom resolve thresholds, and connected-app delivery params.
*   **Monitor V2 (JSON) Resource:** [`examples/resources/groundcover_monitor_v2_json/resource.tf`](./examples/resources/groundcover_monitor_v2_json/resource.tf)
    *   Same as Monitor V2, but `notification_settings.connected_app_params` is a JSON string — for generated configs or tooling that can't model dynamic objects (e.g. Crossplane).
*   **Ingestion Key Resource:** [`examples/resources/groundcover_ingestionkey/resource.tf`](./examples/resources/groundcover_ingestionkey/resource.tf)
    *   Demonstrates how to create and manage ingestion keys for data ingestion.
*   **Logs Pipeline Resource:** [`examples/resources/groundcover_logspipeline/resource.tf`](./examples/resources/groundcover_logspipeline/resource.tf)
    *   Shows how to mark log attributes with `sensitive()` and customize their mask.
*   **Logs Quota Resource:** [`examples/resources/groundcover_logs_quota/resource.tf`](./examples/resources/groundcover_logs_quota/resource.tf)
    *   Demonstrates how to cap the logs (or bytes of logs) a query matches per hour or day, grouped by fields, with warning and block notifications.
*   **Logs Quota Settings Resource:** [`examples/resources/groundcover_logs_quota_settings/resource.tf`](./examples/resources/groundcover_logs_quota_settings/resource.tf)
    *   Demonstrates how to set the interval every logs quota limit is per. The settings can be updated but not created or deleted.
*   **Traces Pipeline Resource:** [`examples/resources/groundcover_tracespipeline/resource.tf`](./examples/resources/groundcover_tracespipeline/resource.tf)
    *   Shows how to configure traces processing pipelines.
*   **Metrics Aggregation Resource:** [`examples/resources/groundcover_metricsaggregation/resource.tf`](./examples/resources/groundcover_metricsaggregation/resource.tf)
    *   Demonstrates how to configure metrics aggregation rules for reducing cardinality.
*   **Metrics Pipeline Resource:** [`examples/resources/groundcover_metricspipeline/resource.tf`](./examples/resources/groundcover_metricspipeline/resource.tf)
    *   Demonstrates how to configure metrics relabeling rules (keep/drop metrics, add labels, raw VM relabel rules).
*   **Storage Management Policy Resource:** [`examples/resources/groundcover_storage_management_policy/resource.tf`](./examples/resources/groundcover_storage_management_policy/resource.tf)
    *   Demonstrates how to manage the per-data-type retention policy (default retention, cold storage, custom rules). Policies can be updated but not created or deleted.
*   **Dashboard Resource:** [`examples/resources/groundcover_dashboard/resource.tf`](./examples/resources/groundcover_dashboard/resource.tf)
    *   Demonstrates how to create and manage dashboards with customizable widgets and layouts.
*   **Data Integration Resource:** [`examples/resources/groundcover_dataintegration/resource.tf`](./examples/resources/groundcover_dataintegration/resource.tf)
    *   Demonstrates how to create and manage data integrations, including MySQL, PostgreSQL, and ClickHouse health metrics and query-statistics collection.
*   **Silence Resource:** [`examples/resources/groundcover_silence/resource.tf`](./examples/resources/groundcover_silence/resource.tf)
    *   Demonstrates how to create and manage alert silences with time windows and matchers.
*   **Recurring Silence Resource:** [`examples/resources/groundcover_recurring_silence/resource.tf`](./examples/resources/groundcover_recurring_silence/resource.tf)
    *   Demonstrates how to create and manage silences that repeat on a daily, weekly, or monthly schedule with per-day timeframes and a timezone.
*   **Connected App Resource:** [`examples/resources/groundcover_connected_app/resource.tf`](./examples/resources/groundcover_connected_app/resource.tf)
    *   Demonstrates how to create and manage integrations with external services (Slack, PagerDuty, MS Teams).
*   **Connected App (JSON) Resource:** [`examples/resources/groundcover_connected_app_json/resource.tf`](./examples/resources/groundcover_connected_app_json/resource.tf)
    *   Same as Connected App, but `data` is a JSON string — for generated configs or tooling that can't model dynamic objects (e.g. Crossplane).
*   **Notification Route Resource:** [`examples/resources/groundcover_notification_route/resource.tf`](./examples/resources/groundcover_notification_route/resource.tf)
    *   Demonstrates how to create and manage notification routes for routing alerts to connected apps, including per-app delivery `params` (Slack channels for `slack-app`, Linear team/project/label options).
*   **Secret Resource:** [`examples/resources/groundcover_secret/resource.tf`](./examples/resources/groundcover_secret/resource.tf)
    *   Demonstrates how to securely store sensitive values and receive reference IDs for use in other resources.
*   **Synthetic Test Resource:** [`examples/resources/groundcover_synthetic_test/resource.tf`](./examples/resources/groundcover_synthetic_test/resource.tf)
    *   Demonstrates how to create and manage synthetic tests for proactive HTTP, SSL/TLS, TCP, and DNS endpoint monitoring with assertions, retries, authentication support, monitor configuration, and notification routing.
*   **Silence Resource:** [`examples/resources/groundcover_silence/resource.tf`](./examples/resources/groundcover_silence/resource.tf)
    *   Demonstrates how to create and manage alert silences with matcher-based targeting.
## Importing Resources

All resources support `terraform import`. To import an existing resource into your Terraform state:

```bash
terraform import groundcover_<resource_type>.<name> <id>
```

For most resources, the import ID is the resource's UUID. Some exceptions:

*   **Ingestion Key:** Import by name: `terraform import groundcover_ingestionkey.example <name>`
*   **Data Integration:** Import using composite key: `terraform import groundcover_dataintegration.example <type>:<id>`
*   **Logs Pipeline:** Singleton resource — use any value: `terraform import groundcover_logspipeline.example any`
*   **Traces Pipeline:** Singleton resource — use any value: `terraform import groundcover_tracespipeline.example any`
*   **Metrics Pipeline:** Singleton resource — use any value: `terraform import groundcover_metricspipeline.example any`
*   **Storage Management Policy:** Import by data type: `terraform import groundcover_storage_management_policy.logs logs`
*   **Logs Quota Settings:** Import by signal: `terraform import groundcover_logs_quota_settings.logs logs`
See each resource's documentation in `docs/resources/` for the exact import syntax.

## Local Development and Testing

To use this provider locally before it is published to the Terraform Registry, follow these steps:

1.  **Build the Provider:**
    Compile the provider binary using the Makefile:
    ```bash
    make build
    ```
    This command typically places the compiled `terraform-provider-groundcover` executable into the `./dist` directory within your project.

2.  **Configure Terraform CLI for Local Override:**
    Terraform needs to know where to find your locally built provider instead of trying to download it from a registry. Create or edit the Terraform CLI configuration file (`~/.terraformrc` on macOS/Linux, `%APPDATA%\terraform.rc` on Windows) and add the following `provider_installation` block:

    ```hcl
    # ~/.terraformrc or %APPDATA%\terraform.rc

    provider_installation {
      # Replace "groundcover-com/groundcover" if you used a different source 
      # address in main.go. Replace the path with the actual absolute path
      # to the directory containing the built provider binary (step 1).
      dev_overrides {
        "registry.terraform.io/groundcover-com/groundcover" = "/Users/<YOUR_HOME_FOLDER>/projects/terraform-provider-groundcover/dist"
        # Example for Windows:
        # "registry.terraform.io/groundcover-com/groundcover" = "C:/Users/<YourUser>/path/to/terraform-provider-groundcover/dist"
      }

      # For all other providers, install them directly from their origin registries.
      direct {}
    }
    ```

    *   **Important:** Replace `registry.terraform.io/groundcover-com/groundcover` if your provider address in `main.go` is different.
    *   **Important:** Replace `/Users/<YOUR_HOME_FOLDER>/projects/terraform-provider-groundcover/dist` with the **absolute path** to the directory containing the `terraform-provider-groundcover` binary built by `make build`.

3.  **Use in a Terraform Project:**
    In a separate directory for your Terraform configuration:
    *   Create a `.tf` file (e.g., `main.tf`).
    *   Declare the provider requirement, ensuring the `source` matches the one used in `dev_overrides`:
        ```hcl
        # main.tf

        terraform {
          required_providers {
            # This 'source' value MUST exactly match:
            # 1. The key used in your ~/.terraformrc dev_overrides block
            # 2. The 'Address' set in your provider's main.go
            groundcover = {
              source = "registry.terraform.io/groundcover-com/groundcover"
              # Version constraint is still good practice, but less critical
              # for local dev as dev_overrides takes precedence.
              # Use ">= 0.1.0" or similar if you haven't tagged releases yet.
              version = ">= 0.0.0"
            }
          }
        }

        # Configure the provider instance
        provider "groundcover" {
          # It's STRONGLY recommended to provide the API key via an environment variable
          # export TF_VAR_groundcover_api_key="YOUR_API_KEY_HERE"
          api_key = var.groundcover_api_key # Use this if defining a variable below

          # Base URL is optional, defaults to api.groundcover.com in the provider code
          api_url = "https://api.groundcover.com" # optional, defaults to https://api.groundcover.com - required only for on-prem backends
          backend_id = "groundcover"              # Your Backend ID can be found in the groundcover UI under Settings->Access->API Keys
          # org_name = "groundcover"              # deprecated: use backend_id instead
        }

        # (Optional but recommended) Define input variables
        variable "groundcover_api_key" {
          type        = string
          description = "groundcover API Key"
          sensitive   = true
        }

        # Define a policy resource using your provider
        resource "groundcover_policy" "test_policy" {
          name        = "My Terraform Test Policy"
          description = "Policy managed via local Terraform provider build"
          claim_role  = "tf-test-claim"
          role = {
            admin  = "admin" # key is "read"/"write"/"admin" - value is ignored
          }

          # Example data_scope (adjust based on actual API needs)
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
                      value = "my-prod-cluster"
                    }
                  ]
                },
                {
                  key    = "namespace"
                  origin = "root"
                  type   = "string"
                  filters = [
                    {
                      op    = "not_match"
                      value = "kube-system"
                    }
                  ]
                }
              ]
            }
          }
        }

        output "policy_id" {
          value = groundcover_policy.test_policy.uuid
        }

        output "policy_revision" {
          value = groundcover_policy.test_policy.revision_number
        }
        ```
    *   Run `terraform init`. Terraform will detect the `dev_overrides` and use your local build.

## Requirements

*   [Terraform](https://www.terraform.io/downloads.html) >= 1.0 (Check `required_version` if specified in `main.tf`)
*   [Go](https://golang.org/doc/install) >= 1.25.7 (to build the provider plugin)
*   groundcover Account and API Key.

## Provider Reference

Configure the groundcover provider in your Terraform configuration:

```hcl
provider "groundcover" {
  # api_key    = "YOUR_API_KEY" # Required
  # backend_id = "YOUR_BACKEND_ID" # Required - can be found in the groundcover UI under Settings->Access->API Keys
  # api_url    = "https://api.your-instance.groundcover.com" # Optional
}
```

### Arguments

*   `api_key` (String, Required, Sensitive): Your groundcover API key. It is strongly recommended to configure this using the `GROUNDCOVER_API_KEY` environment variable rather than hardcoding it.
*   `backend_id` (String, Required): Your groundcover Backend ID. Can be found in the groundcover UI under Settings->Access->API Keys. Can also be set via the `GROUNDCOVER_BACKEND_ID` environment variable.
*   `api_url` (String, Optional): The base URL for the groundcover API. Defaults to `https://api.groundcover.com` if not specified. Can also be set via the `GROUNDCOVER_API_URL` environment variable.

## Testing

The provider includes comprehensive acceptance tests for all resources. To run the tests, you'll need access to a groundcover environment.

### Prerequisites

To run groundcover tests, you'll need at minimum:
- A valid groundcover Backend ID
- The groundcover API URL 
- A valid groundcover API Key

Set the required environment variables:

```bash
# Required for all tests
export GROUNDCOVER_API_KEY="your-api-key-here"             # Your groundcover API key
export GROUNDCOVER_API_URL="https://api.groundcover.com/"  # groundcover API URL
export GROUNDCOVER_BACKEND_ID="your-backend-id"            # Your groundcover Backend ID

# Required only for Ingestion Key resource tests (requires in-cloud backend)
export GROUNDCOVER_INCLOUD_BACKEND_ID="your-in-cloud-backend-id"  # In-cloud backend ID for ingestion key tests
```

Note: The `GROUNDCOVER_ORG_NAME` environment variable is deprecated. Use `GROUNDCOVER_BACKEND_ID` instead.

### Running Tests

```bash
# Run all acceptance tests
TF_ACC=1 go test ./internal/provider -v

# Run acceptance tests with coverage reporting
TF_ACC=1 go test ./internal/provider -v -cover

# Run specific resource tests
TF_ACC=1 go test ./internal/provider -v -run TestAccPolicyResource
TF_ACC=1 go test ./internal/provider -v -run TestAccServiceAccountResource
TF_ACC=1 go test ./internal/provider -v -run TestAccMonitorResource
TF_ACC=1 go test ./internal/provider -v -run TestAccMonitorV2Resource
TF_ACC=1 TF_ACC_MONITOR_V2_ALL_QUERY_TYPES=1 go test ./internal/provider -v -run TestAccMonitorV2Resource_allSupportedQueryTypes
TF_ACC=1 go test ./internal/provider -v -run TestAccApiKeyResource
TF_ACC=1 go test ./internal/provider -v -run TestAccLogsPipelineResource
TF_ACC=1 go test ./internal/provider -v -run TestAccLogsQuotaResource
TF_ACC=1 go test ./internal/provider -v -run TestAccLogsQuotaSettingsResource
TF_ACC=1 go test ./internal/provider -v -run TestAccMetricsAggregationResource
TF_ACC=1 go test ./internal/provider -v -run TestAccMetricsPipelineResource
TF_ACC=1 go test ./internal/provider -v -run TestAccIngestionKeyResource
TF_ACC=1 go test ./internal/provider -v -run TestAccDashboardResource
TF_ACC=1 go test ./internal/provider -v -run TestAccDataIntegrationResource
TF_ACC=1 go test ./internal/provider -v -run TestAccSyntheticTestResource
TF_ACC=1 go test ./internal/provider -v -run TestAccTracesPipelineResource
TF_ACC=1 go test ./internal/provider -v -run TestAccSilenceResource
TF_ACC=1 go test ./internal/provider -v -run TestAccRecurringSilenceResource
TF_ACC=1 go test ./internal/provider -v -run TestAccConnectedAppJson
TF_ACC=1 go test ./internal/provider -v -run TestAccSkillResource

# Run unit tests only (no API calls required)
go test ./internal/provider -v
```

### Test Coverage

The provider includes comprehensive acceptance tests covering:
- **Create, Read, Update, Delete (CRUD)** operations for all resources
- **Import functionality** to ensure resources can be imported into Terraform state
- **Disappears testing** to verify proper handling when resources are deleted outside Terraform
- **Complex configurations** including resource relationships and advanced features
- **Error handling** validation for various API error conditions

### Test Architecture

The test suite includes:
- **Acceptance tests** that interact with real groundcover API endpoints
- **Unit tests** for utility functions (YAML parsing, error handling)
- **Retry logic** to handle eventual consistency in cloud APIs
- **Environment-specific configurations** for different backend types (in-cluster and in-cloud)

## Resource Reference

See the [REFERENCE.md](./REFERENCE.md) file for detailed documentation of each resource.
For detailed examples of how to use each resource, see the [examples](./examples) directory.
