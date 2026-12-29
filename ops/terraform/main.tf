# 有効にする API、イメージの置き場、サービスアカウントと権限（docs/adr/0010-publishing.md）

resource "google_project_service" "enabled" {
  for_each = toset([
    "alloydb.googleapis.com",
    "apikeys.googleapis.com",
    "artifactregistry.googleapis.com",
    "bigquery.googleapis.com",
    "billingbudgets.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "cloudscheduler.googleapis.com",
    "identitytoolkit.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "monitoring.googleapis.com",
    "run.googleapis.com",
    "secretmanager.googleapis.com",
    "serviceusage.googleapis.com",
    "storage.googleapis.com",
    "sts.googleapis.com",
  ])
  service            = each.key
  disable_on_destroy = false
}

resource "google_artifact_registry_repository" "images" {
  repository_id = "storechat"
  location      = var.region
  format        = "DOCKER"

  # 配備のたびに増える古いイメージを消す。消した版は戻せない。設定の変更は、効くまで約 1 日かかる。
  cleanup_policy_dry_run = false

  # 残す条件と消す条件の両方に当たる版は、残る
  cleanup_policies {
    id     = "delete-older-than-30-days"
    action = "DELETE"

    condition {
      tag_state  = "ANY"
      older_than = "2592000s"
    }
  }

  # パッケージ（api・web）ごとに、新しい 10 版。前のリビジョンへ戻すとき（ops/README.md）と Job の分を残す。
  # 手元の push は 1 回で 3 版（index と、その中の manifest 2 つ）になるので、多めにする
  cleanup_policies {
    id     = "keep-latest-10"
    action = "KEEP"

    most_recent_versions {
      keep_count = 10
    }
  }

  depends_on = [google_project_service.enabled]
}

# 画面・API・DB の準備・集計のバッチ・予測で、サービスアカウントを分ける
resource "google_service_account" "web" {
  account_id   = "storechat-web"
  display_name = "StoreChat web"
  depends_on   = [google_project_service.enabled]
}

resource "google_service_account" "api" {
  account_id   = "storechat-api"
  display_name = "StoreChat API"
  depends_on   = [google_project_service.enabled]
}

resource "google_service_account" "db" {
  account_id   = "storechat-db"
  display_name = "StoreChat database setup"
  depends_on   = [google_project_service.enabled]
}

resource "google_service_account" "batch" {
  account_id   = "storechat-batch"
  display_name = "StoreChat batch"
  depends_on   = [google_project_service.enabled]
}

resource "google_service_account" "forecast" {
  account_id   = "storechat-forecast"
  display_name = "StoreChat forecast"
  depends_on   = [google_project_service.enabled]
}

# AlloyDB へ繋ぐのは、API・DB の準備・集計のバッチ・予測だけ。画面は繋がない
locals {
  database_roles = ["roles/alloydb.client", "roles/serviceusage.serviceUsageConsumer"]
  database_members = {
    api      = google_service_account.api.member
    db       = google_service_account.db.member
    batch    = google_service_account.batch.member
    forecast = google_service_account.forecast.member
  }
  database_bindings = {
    for pair in setproduct(keys(local.database_members), local.database_roles) :
    "${pair[0]} ${pair[1]}" => { member = local.database_members[pair[0]], role = pair[1] }
  }
}

resource "google_project_iam_member" "database" {
  for_each = local.database_bindings
  project  = var.project_id
  role     = each.value.role
  member   = each.value.member

  depends_on = [google_project_service.enabled]
}
