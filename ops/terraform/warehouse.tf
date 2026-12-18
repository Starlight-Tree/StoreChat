# 集計の置き場（BigQuery）と、集計のバッチが使う権限（docs/adr/0042-warehouse-batch.md）。
# ここで作るのは、データセットと権限だけ。表は、バッチが作る。

locals {
  warehouse_datasets = {
    storechat_raw  = "StoreChat: DB から写した明細"
    storechat_mart = "StoreChat: 集計の結果"
  }
}

resource "google_bigquery_dataset" "warehouse" {
  for_each    = local.warehouse_datasets
  dataset_id  = each.key
  description = each.value
  location    = var.region

  depends_on = [google_project_service.enabled]
}

# バッチは、この 2 つのデータセットの中でだけ、表を作って読み書きする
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
