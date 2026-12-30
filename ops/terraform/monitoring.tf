# 稼働チェックとメールの通知（docs/adr/0011-monitoring.md）

resource "google_monitoring_notification_channel" "email" {
  display_name = "StoreChat の通知"
  type         = "email"
  labels       = { email_address = var.alert_email }
  depends_on   = [google_project_service.enabled]
}

data "google_cloud_run_v2_service" "app" {
  for_each = var.app_deployed ? toset(["web", "api"]) : toset([])
  name     = "storechat-${each.key}"
  location = var.region
}

locals {
  paths = { web = "/login", api = "/health" }
  checks = {
    for key, service in data.google_cloud_run_v2_service.app : key => { url = service.uri, path = local.paths[key] }
  }
}

resource "google_monitoring_uptime_check_config" "check" {
  for_each     = local.checks
  display_name = "storechat-${each.key}"
  timeout      = "10s"
  period       = "300s"
  # 3 か所（選べる最少の数）。書かないと、全地域の 6 か所になる
  selected_regions = ["ASIA_PACIFIC", "EUROPE", "SOUTH_AMERICA"]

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

# 夜の処理（データを足すジョブ・集計のバッチ・予測）の実行が失敗したら、メールで知らせる
# （docs/adr/0042-warehouse-batch.md・0089-forecast-after-batch.md・0090-daily-synthetic-data.md）。
# 時系列はジョブごとなので、どちらの失敗かは、通知の job_name で分かる。
# 数は、実行が終わったときだけ入る。1 回の失敗ですぐ開き（duration 0）、30 分で閉じて、次の日の失敗でまた知らせる
# （開いている間は、同じ時系列の次の失敗を知らせない）。書き方は公式の https://docs.cloud.google.com/monitoring/alerts/concepts-indepth 。
# result の値（succeeded・failed）は、本番の記録で確かめた。料金は 1 条件 月 $0.35（2027-09-01 より前には始まらない）
resource "google_monitoring_alert_policy" "batch_failed" {
  count        = var.app_deployed ? 1 : 0
  display_name = "夜の処理（storechat-sources・storechat-batch・storechat-forecast）が失敗した"
  combiner     = "OR"

  conditions {
    display_name = "ジョブの実行が失敗で終わった"

    condition_threshold {
      filter = join(" AND ", [
        "metric.type = \"run.googleapis.com/job/completed_execution_count\"",
        "resource.type = \"cloud_run_job\"",
        "resource.labels.job_name = one_of(\"storechat-sources\", \"storechat-batch\", \"storechat-forecast\")",
        "metric.labels.result = \"failed\"",
      ])
      comparison      = "COMPARISON_GT"
      threshold_value = 0
      duration        = "0s"

      aggregations {
        alignment_period   = "300s"
        per_series_aligner = "ALIGN_SUM"
      }
    }
  }

  alert_strategy {
    auto_close = "1800s"
  }

  notification_channels = [google_monitoring_notification_channel.email.id]
}
