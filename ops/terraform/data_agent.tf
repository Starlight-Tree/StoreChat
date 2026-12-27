# 用意した集計で答えられない質問を調べる AI（BigQuery の会話型分析のエージェント）と、それを呼ぶ専用のサービスアカウント
# （docs/adr/0072-bigquery-fallback.md）。SQL は、呼んだサービスアカウントの権限で流れる。
# 公式: https://docs.cloud.google.com/gemini/data-agents/conversational-analytics-api/access-control

locals {
  # 調べる AI に見せる表
  explorer_tables = {
    storechat_mart          = ["agg_store_month", "agg_product_month", "agg_store_hour_month", "agg_store_product_month"]
    storechat_raw_pos       = ["sales_daily", "store_daily", "hourly_sales", "products", "stores", "categories", "regions"]
    storechat_raw_inventory = ["inventory_daily", "delivery_schedules"]
    storechat_raw_members   = ["member_visits", "members"]
  }
}

# main.tf の一覧に足すと、プロジェクト番号の読み取りが遅れて、GitHub のログインの権限が作り直しになる。分けて置く
resource "google_project_service" "data_agent" {
  for_each           = toset(["cloudaicompanion.googleapis.com", "geminidataanalytics.googleapis.com"])
  service            = each.key
  disable_on_destroy = false
}

resource "google_gemini_data_analytics_data_agent" "explorer" {
  data_agent_id = "storechat-explorer"
  location      = var.region
  description   = "StoreChat: 用意した集計で答えられない質問を調べる（ADR-0072）"

  data_analytics_agent {
    published_context {
      system_instruction = file("${path.module}/data-agent-instruction.txt")

      datasource_references {
        bq {
          dynamic "table_references" {
            for_each = flatten([for dataset, tables in local.explorer_tables : [for table in tables : { dataset = dataset, table = table }]])
            content {
              project_id = var.project_id
              dataset_id = table_references.value.dataset
              table_id   = table_references.value.table
            }
          }
        }
      }

      options {
        datasource {
          big_query_max_billed_bytes = 1073741824 # SQL 1 本で読む量の上限（1 GiB）
        }
      }
    }
  }

  depends_on = [google_project_service.data_agent]
}

resource "google_service_account" "explorer" {
  account_id   = "storechat-explorer"
  display_name = "StoreChat explorer (asks the data agent, read-only)"
}

# 使えるエージェントは、この 1 つだけ
resource "google_gemini_data_analytics_data_agent_iam_member" "explorer" {
  data_agent_id = google_gemini_data_analytics_data_agent.explorer.data_agent_id
  location      = var.region
  role          = "roles/geminidataanalytics.dataAgentUser"
  member        = google_service_account.explorer.member
}

# 読めるのは、集計の置き場の 5 つのデータセットだけ。書く権限は付けない
resource "google_bigquery_dataset_iam_member" "explorer" {
  for_each   = google_bigquery_dataset.warehouse
  dataset_id = each.value.dataset_id
  role       = "roles/bigquery.dataViewer"
  member     = google_service_account.explorer.member
}

# 例外: 問い合わせを流す権限は、データセット単位では付けられないので、プロジェクトに付ける
resource "google_project_iam_member" "explorer_jobs" {
  project = var.project_id
  role    = "roles/bigquery.jobUser"
  member  = google_service_account.explorer.member
}

# 例外: 採用した見本を付けて聞く権限も、プロジェクトに付ける。調べる AI の設定を変える権限は入らない（docs/adr/0075-adopted-queries.md）
resource "google_project_iam_member" "explorer_stateless_chat" {
  project = var.project_id
  role    = "roles/geminidataanalytics.dataAgentStatelessUser"
  member  = google_service_account.explorer.member
}

# API（storechat-api）だけが、このサービスアカウントになりかわれる
resource "google_service_account_iam_member" "explorer_by_api" {
  service_account_id = google_service_account.explorer.name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = google_service_account.api.member
}
