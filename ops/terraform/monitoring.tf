# 稼働チェックとメールの通知（docs/adr/0011-monitoring.md）

resource "google_monitoring_notification_channel" "email" {
  display_name = "StoreChat の通知"
  type         = "email"
  labels       = { email_address = var.alert_email }
  depends_on   = [google_project_service.enabled]
}

locals {
  checks = var.image_tag == null ? {} : {
    web = { url = google_cloud_run_v2_service.web[0].uri, path = "/login" }
    api = { url = google_cloud_run_v2_service.api[0].uri, path = "/health" }
  }
}

resource "google_monitoring_uptime_check_config" "check" {
  for_each     = local.checks
  display_name = "storechat-${each.key}"
  timeout      = "10s"
  period       = "300s"

  http_check {
    path         = each.value.path
    port         = 443
    use_ssl      = true
    validate_ssl = true
  }

  monitored_resource {
    type = "uptime_url"
    labels = {
      project_id = var.project_id
      host       = trimprefix(each.value.url, "https://")
    }
  }
}

resource "google_monitoring_alert_policy" "down" {
  for_each     = local.checks
  display_name = "storechat-${each.key} が開けない"
  combiner     = "OR"

  conditions {
    display_name = "稼働チェックの失敗が 10 分続く"

    condition_threshold {
      filter = join(" AND ", [
        "metric.type = \"monitoring.googleapis.com/uptime_check/check_passed\"",
        "resource.type = \"uptime_url\"",
        "metric.labels.check_id = \"${google_monitoring_uptime_check_config.check[each.key].uptime_check_id}\"",
      ])
      comparison = "COMPARISON_GT"
      # 失敗した確認の拠点が 2 つ以上（1 つだけの失敗は、拠点側の問題がある）
      threshold_value = 1
      duration        = "600s"

      aggregations {
        alignment_period     = "600s"
        per_series_aligner   = "ALIGN_NEXT_OLDER"
        cross_series_reducer = "REDUCE_COUNT_FALSE"
        group_by_fields      = ["resource.label.host"]
      }
    }
  }

  notification_channels = [google_monitoring_notification_channel.email.id]
}
