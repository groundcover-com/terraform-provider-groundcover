terraform {
  required_providers {
    groundcover = {
      source = "groundcover-com/groundcover"
    }
  }
}

resource "groundcover_logs_quota_settings" "logs" {
  interval = "day"
}
