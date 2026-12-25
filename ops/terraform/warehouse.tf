# 集計の置き場（BigQuery）、その権限、バッチを毎日動かす Cloud Scheduler
# （docs/adr/0042-warehouse-batch.md・0046-source-systems.md）。表は、バッチが作る。

locals {
  warehouse_datasets = {
    storechat_raw_pos       = "StoreChat: レジの明細"
    storechat_raw_inventory = "StoreChat: 在庫の明細"
    storechat_raw_members   = "StoreChat: 会員の明細"
    storechat_raw_weather   = "StoreChat: 気温の明細"
    storechat_mart          = "StoreChat: 集計の結果"
  }
}

resource "google_bigquery_dataset" "warehouse" {
  for_each    = local.warehouse_datasets
  dataset_id  = each.key
  description = each.value
  location    = var.region

  depends_on = [google_project_service.enabled]
}

# バッチは、このデータセットの中でだけ、表を作って読み書きする
resource "google_bigquery_dataset_iam_member" "batch" {
  for_each   = google_bigquery_dataset.warehouse
  dataset_id = each.value.dataset_id
  role       = "roles/bigquery.dataEditor"
  member     = google_service_account.batch.member
}

# 例外: 載せる・問い合わせるジョブを流す権限は、データセット単位では付けられないので、プロジェクトに付ける
resource "google_project_iam_member" "batch_jobs" {
  project = var.project_id
  role    = "roles/bigquery.jobUser"
  member  = google_service_account.batch.member

  depends_on = [google_project_service.enabled]
}

# 元の DB にデータを入れるジョブ（storechat-sources）は、専用のサービスアカウントで動く。
# DB につなぐ権限と秘密は source_copy.tf。バケットなど、ほかの権限は付けない
resource "google_service_account" "sources" {
  account_id   = "storechat-sources"
  display_name = "StoreChat sources (fills the source DB)"
  depends_on   = [google_project_service.enabled]
}

# 日次の実行: Cloud Scheduler が 1 日 1 回、ジョブ storechat-batch を動かす API を呼ぶ。
# 引数はジョブの既定（run -latest -lookback 1。ops/terraform-app）。呼ぶのは専用のサービスアカウントで、できるのは、このジョブを動かすことと、デモのアカウントを戻すこと（identity_platform.tf）、ストリームの停止（source_copy.tf）だけ。
# 書き方は公式の https://docs.cloud.google.com/run/docs/execute/jobs-on-schedule 。料金は 1 本 月 $0.10（無料の 3 本は、同じ請求先で使用済み）
resource "google_service_account" "scheduler" {
  account_id   = "storechat-scheduler"
  display_name = "StoreChat scheduler (runs the daily batch)"
  depends_on   = [google_project_service.enabled]
}

resource "google_cloud_run_v2_job_iam_member" "scheduler" {
  count    = var.app_deployed ? 1 : 0
  location = var.region
  name     = "storechat-batch"
  role     = "roles/run.invoker"
  member   = google_service_account.scheduler.member
}

resource "google_cloud_scheduler_job" "batch_daily" {
  count     = var.app_deployed ? 1 : 0
  name      = "storechat-batch-daily"
  region    = var.region
  schedule  = "0 0 * * *"
  time_zone = "Asia/Tokyo"

  http_target {
    http_method = "POST"
    uri         = "https://run.googleapis.com/v2/projects/${var.project_id}/locations/${var.region}/jobs/storechat-batch:run"

    oauth_token {
      service_account_email = google_service_account.scheduler.email
    }
  }

  depends_on = [google_cloud_run_v2_job_iam_member.scheduler]
}
