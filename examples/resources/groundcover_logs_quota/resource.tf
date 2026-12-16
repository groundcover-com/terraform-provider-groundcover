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

resource "groundcover_logs_quota" "checkout_debug" {
  name        = "checkout debug logs"
  description = "Caps the debug logs of each checkout namespace"
  query       = "workload:checkout level:debug"
  unit        = "bytes"
  limit       = 10737418240
  group_by    = ["namespace"]
  settings_id = groundcover_logs_quota_settings.logs.id
}

resource "groundcover_logs_quota" "payments" {
  name        = "payments logs"
  query       = "namespace:payments"
  unit        = "count"
  limit       = 50000000
  group_by    = ["workload", "level"]
  settings_id = groundcover_logs_quota_settings.logs.id

  notifications {
    method          = "connectedApps"
    connected_apps  = ["00000000-0000-0000-0000-000000000001"]
    warning_percent = 80
    block_enabled   = true

    connected_app_params = {
      "00000000-0000-0000-0000-000000000001" = {
        channels = [{ id = "C0123456789", name = "payments-alerts" }]
      }
    }
  }
}
