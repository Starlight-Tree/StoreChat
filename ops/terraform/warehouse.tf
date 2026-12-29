# 集計の置き場（BigQuery）と、その権限（docs/adr/0042-warehouse-batch.md・0046-source-systems.md）。表は、バッチが作る。
# バッチを毎日動かすのは nightly.tf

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
