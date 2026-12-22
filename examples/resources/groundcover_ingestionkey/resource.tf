# examples/resources/groundcover_ingestionkey/resource.tf

terraform {
  required_providers {
    groundcover = {
      source  = "registry.terraform.io/groundcover-com/groundcover"
      version = ">= 0.6.0" # Replace with actual version constraint
    }
  }
}

provider "groundcover" {
  # Configure API key and Org Name via environment variables
  # export TF_VAR_groundcover_api_key="YOUR_API_KEY"
  # export TF_VAR_groundcover_backend_id="YOUR_BACKEND_ID"
  api_key    = var.groundcover_api_key
  backend_id = var.groundcover_backend_id
  # api_url = "..." # Optional: Override default API URL
}

variable "groundcover_api_key" {
  type        = string
  description = "groundcover API Key"
  sensitive   = true
}

variable "groundcover_backend_id" {
  type        = string
  description = "groundcover Backend ID"
}

# Example Ingestion Key with type "sensor"
resource "groundcover_ingestionkey" "example" {
  name = "terraform-provider-example-ingestion-key"
  type = "sensor" # Valid values: "sensor", "rum", "thirdParty"

  # Optional: Enable remote configuration
  remote_config = true

  # Optional: Add tags
  tags = ["terraform", "example", "sensor"]
}

# Example sensor key limited to one customer cluster. A sensor that uses it for another cluster or env is refused.
# Changing cluster or env replaces the key, and the new key has a new value, so redeploy the sensors that use it.
# To switch them over without a gap, add a second key with the new scope, roll it out to the sensors, check that
# they report, and only then remove the old key.
resource "groundcover_ingestionkey" "scoped" {
  name          = "terraform-provider-scoped-ingestion-key"
  type          = "sensor"
  remote_config = true # Required for cluster and env

  # Omit env to allow every env. env = "" limits the key to clusters installed without an env.
  cluster = "customer-cluster-1"
  env     = "prod"
}

# Example Ingestion Key with minimal configuration
resource "groundcover_ingestionkey" "minimal" {
  name = "terraform-provider-minimal-key"
  type = "sensor"
}

output "ingestionkey_example_key" {
  description = "The key value of the example ingestion key (sensitive)."
  value       = groundcover_ingestionkey.example.key
  sensitive   = true
}

output "ingestionkey_example_creation_date" {
  description = "The creation date of the example ingestion key."
  value       = groundcover_ingestionkey.example.creation_date
}

output "ingestionkey_example_created_by" {
  description = "The user who created the example ingestion key."
  value       = groundcover_ingestionkey.example.created_by
}

output "ingestionkey_minimal_key" {
  description = "The key value of the minimal ingestion key (sensitive)."
  value       = groundcover_ingestionkey.minimal.key
  sensitive   = true
}
