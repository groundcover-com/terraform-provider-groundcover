# examples/resources/groundcover_serviceaccount/resource.tf

terraform {
  required_providers {
    groundcover = {
      source  = "registry.terraform.io/groundcover-com/groundcover"
      version = ">= 0.0.0" # Replace with actual version constraint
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

# The API key this provider uses must belong to a service account with a policy
# that sets api_keys = "edit" explicitly. The admin role's default isn't enough,
# and the provider can't grant access above its own service account's.
# A person with admin access has to set this in the groundcover UI before you
# apply: the API key can't add the opt-in to its own policies. If the service
# account holds only the built-in "groundcover Admin" policy, which can't be
# edited, create a policy like this one in the UI and add it to the account:
#
# resource "groundcover_policy" "terraform" {
#   name = "terraform"
#   role = {
#     admin = "admin"
#   }
#   feature_permissions = {
#     api_keys = "edit"
#   }
# }

# Example Policy (required for Service Account)
resource "groundcover_policy" "example" {
  name = "terraform-provider-sa-example-policy"
  role = {
    read = "read" # Grant read-only role
  }
  description = "Example policy for service account resource example."
}

# Example Service Account
resource "groundcover_serviceaccount" "example" {
  name        = "terraform-provider-example-sa"
  email       = "terraform-sa@example.com" # Optional: specify an email
  description = "Service account created via Terraform example."

  policy_uuids = [
    groundcover_policy.example.uuid, # Link to the example policy
  ]
}

output "serviceaccount_example_id" {
  description = "The ID of the example Service Account."
  value       = groundcover_serviceaccount.example.id
}

output "serviceaccount_example_email" {
  description = "The email of the example Service Account."
  value       = groundcover_serviceaccount.example.email
} 