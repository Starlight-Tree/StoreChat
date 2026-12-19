# 集計の置き場（BigQuery）と、システムのファイルの置き場（Cloud Storage）、その権限、バッチを毎日動かす Cloud Scheduler
# （docs/adr/0042-warehouse-batch.md・0046-source-systems.md）。表は、バッチが作る。

locals {
  warehouse_datasets = {
    storechat_raw           = "StoreChat: DB から写した明細"
    storechat_raw_pos       = "StoreChat: レジの明細"
    storechat_raw_inventory = "StoreChat: 在庫の明細"
    storechat_raw_members   = "StoreChat: 会員の明細"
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

# 置き場: レジ・在庫・会員のシステムが出す、明細のファイル（CSV）と送り状。システムごとのフォルダ（pos/・inventory/・members/）
resource "google_storage_bucket" "landing" {
  name                        = "${var.project_id}-storechat-landing"
  location                    = var.region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  depends_on = [google_project_service.enabled]
}

# バッチが読む権限（レジのフォルダに書く権限は、下）。BigQuery の load job には、オブジェクトを読む権限と、バケットの情報を読む権限が要る
resource "google_storage_bucket_iam_member" "batch_landing" {
  for_each = toset(["roles/storage.objectViewer", "roles/storage.legacyBucketReader"])
  bucket   = google_storage_bucket.landing.name
  role     = each.value
  member   = google_service_account.batch.member
}

# ファイルを出すジョブ（storechat-sources）は、専用のサービスアカウントで、置き場に書くだけ。
# 同じ名前に上書きするので、消す権限も要る。DB や秘密の権限は付けない
resource "google_service_account" "sources" {
  account_id   = "storechat-sources"
  display_name = "StoreChat sources (writes the system files)"
  depends_on   = [google_project_service.enabled]
}

resource "google_storage_bucket_iam_member" "sources_landing" {
  bucket = google_storage_bucket.landing.name
  role   = "roles/storage.objectUser"
  member = google_service_account.sources.member
}

# 模擬のレジ（サービス storechat-pos）。データは自分で作ってメモリに持つので、権限は何も付けない
resource "google_service_account" "pos" {
  account_id   = "storechat-pos"
  display_name = "StoreChat stand-in register"
  depends_on   = [google_project_service.enabled]
}

# 公開しない。呼べるのは、受け取るバッチだけ
resource "google_cloud_run_v2_service_iam_member" "pos_batch" {
  count    = var.app_deployed ? 1 : 0
  location = var.region
  name     = "storechat-pos"
  role     = "roles/run.invoker"
  member   = google_service_account.batch.member
}

# バッチは、レジから受け取ったファイルを、置き場のレジのフォルダ（pos/）にだけ書ける（同じ名前に上書きするので、消す権限も要る）
resource "google_storage_bucket_iam_member" "batch_landing_pos" {
  bucket = google_storage_bucket.landing.name
  role   = "roles/storage.objectUser"
  member = google_service_account.batch.member

  condition {
    title      = "pos-folder-only"
    expression = "resource.name.startsWith(\"projects/_/buckets/${google_storage_bucket.landing.name}/objects/pos/\")"
  }
}

# 日次の実行: Cloud Scheduler が 1 日 1 回、ジョブ storechat-batch を動かす API を呼ぶ。
# 引数はジョブの既定（run -latest。ops/terraform-app）。呼ぶのは専用のサービスアカウントで、できるのはこのジョブを動かすことだけ。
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
