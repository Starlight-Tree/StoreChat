# GitHub Actions からの配備の入り口と、配備に要る権限（docs/adr/0016-deploy-from-ci.md）。
# 鍵は使わない。GitHub が出すその場限りのトークンを、Google Cloud のトークンに替える（Workload Identity Federation）。
# プール github は、同じプロジェクトの MixSim の Terraform が作ったもの。ここでは、StoreChat の受け口だけを足す。

locals {
  # リポジトリ Starlight-Tree/StoreChat と、その持ち主の ID。名前はあとで別の人が取れるので、番号で指定する。
  # 別のリポジトリで使うときは、2 つの ID と、下の github_subject の名前を書き換える
  github_repository_id = "1489617025"
  github_owner_id      = "154563471"
  github_pool          = "github"

  # 配備のジョブのトークンの sub（gh api repos/<owner>/<repo>/actions/oidc/customization/sub の sub_claim_prefix＋environment）
  github_subject = "repo:Starlight-Tree@${local.github_owner_id}/StoreChat@${local.github_repository_id}:environment:production"

  # 基盤層の plan だけを見る読み取り専用ジョブの sub（environment は使わない。承認は要らないため）
  github_subject_infra_plan = "repo:Starlight-Tree@${local.github_owner_id}/StoreChat@${local.github_repository_id}:ref:refs/heads/main"
}

resource "google_iam_workload_identity_pool_provider" "github" {
  workload_identity_pool_id          = local.github_pool
  workload_identity_pool_provider_id = "storechat-github"
  display_name                       = "StoreChat (GitHub)"

  # このリポジトリの main の、environment production のジョブのトークンだけを受ける
  attribute_condition = join(" && ", [
    "assertion.repository_id == '${local.github_repository_id}'",
    "assertion.repository_owner_id == '${local.github_owner_id}'",
    "assertion.environment == 'production'",
    "assertion.ref == 'refs/heads/main'",
  ])

  attribute_mapping = {
    "google.subject" = "assertion.sub"
  }

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }

  depends_on = [google_project_service.enabled]
}

resource "google_service_account" "deploy" {
  account_id   = "storechat-deploy"
  display_name = "StoreChat deploy (GitHub Actions)"
  depends_on   = [google_project_service.enabled]
}

resource "google_service_account_iam_member" "deploy_github" {
  service_account_id = google_service_account.deploy.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principal://iam.googleapis.com/projects/${data.google_project.this.number}/locations/global/workloadIdentityPools/${local.github_pool}/subject/${local.github_subject}"

  depends_on = [google_iam_workload_identity_pool_provider.github]
}

# ここから下は、配備に要る権限だけ。次の 1 つを除いて、StoreChat のものだけに付ける

resource "google_artifact_registry_repository_iam_member" "deploy" {
  location   = google_artifact_registry_repository.images.location
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.deploy.member
}

resource "google_cloud_run_v2_service_iam_member" "deploy" {
  for_each = local.services
  location = var.region
  name     = each.key
  role     = "roles/run.developer"
  member   = google_service_account.deploy.member
}

resource "google_cloud_run_v2_job_iam_member" "deploy" {
  for_each = local.jobs
  location = var.region
  name     = each.key
  role     = "roles/run.developer"
  member   = google_service_account.deploy.member
}

# サービスと Job は、それぞれのサービスアカウントで動くので、それを指定できるようにする
resource "google_service_account_iam_member" "deploy_act_as" {
  for_each = {
    web      = google_service_account.web.name
    api      = google_service_account.api.name
    db       = google_service_account.db.name
    batch    = google_service_account.batch.name
    sources  = google_service_account.sources.name
    forecast = google_service_account.forecast.name
  }
  service_account_id = each.value
  role               = "roles/iam.serviceAccountUser"
  member             = google_service_account.deploy.member
}

# 例外: 更新が終わるのを待つ操作は、サービス単位では許せないので、これだけプロジェクトに付ける（読むだけ）
resource "google_project_iam_custom_role" "deploy_wait" {
  role_id     = "storechatDeployWait"
  title       = "StoreChat deploy: wait for Cloud Run operations"
  permissions = ["run.operations.get"]
  depends_on  = [google_project_service.enabled]
}

resource "google_project_iam_member" "deploy_wait" {
  project = var.project_id
  role    = google_project_iam_custom_role.deploy_wait.name
  member  = google_service_account.deploy.member
}

# アプリ（ops/terraform-app）の Terraform の状態の置き場
resource "google_storage_bucket" "app_state" {
  name                        = "${var.project_id}-storechat-app-tfstate"
  location                    = var.region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  versioning {
    enabled = true
  }

  lifecycle {
    prevent_destroy = true
  }

  depends_on = [google_project_service.enabled]
}

resource "google_storage_bucket_iam_member" "deploy_state" {
  bucket = google_storage_bucket.app_state.name
  role   = "roles/storage.objectUser"
  member = google_service_account.deploy.member
}

# 基盤層の差分を、承認なしで見るだけの受け口（apply はしない。読み取り専用）
resource "google_iam_workload_identity_pool_provider" "github_infra_plan" {
  workload_identity_pool_id          = local.github_pool
  workload_identity_pool_provider_id = "storechat-infra-plan"
  display_name                       = "StoreChat (infra plan)"

  attribute_condition = join(" && ", [
    "assertion.repository_id == '${local.github_repository_id}'",
    "assertion.repository_owner_id == '${local.github_owner_id}'",
    "assertion.ref == 'refs/heads/main'",
  ])

  attribute_mapping = {
    "google.subject" = "assertion.sub"
  }

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }

  depends_on = [google_project_service.enabled]
}

resource "google_service_account" "infra_plan" {
  account_id   = "storechat-infra-plan"
  display_name = "StoreChat infra plan (read-only, GitHub Actions)"
  depends_on   = [google_project_service.enabled]
}

resource "google_service_account_iam_member" "infra_plan_github" {
  service_account_id = google_service_account.infra_plan.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principal://iam.googleapis.com/projects/${data.google_project.this.number}/locations/global/workloadIdentityPools/${local.github_pool}/subject/${local.github_subject_infra_plan}"

  depends_on = [google_iam_workload_identity_pool_provider.github_infra_plan]
}

# 読むだけ（Secret の値は含まない。Viewer に secretAccessor は無い）
resource "google_project_iam_member" "infra_plan_viewer" {
  project = var.project_id
  role    = "roles/viewer"
  member  = google_service_account.infra_plan.member

  depends_on = [google_project_service.enabled]
}

# plan でも、state のロックファイルの作成・削除だけは書き込みが要る（state の中身は読むだけ）
resource "google_storage_bucket_iam_member" "infra_plan_state" {
  bucket = var.infra_state_bucket
  role   = "roles/storage.objectUser"
  member = google_service_account.infra_plan.member
}

# provider の user_project_override で、呼び出しをこのプロジェクトに数える。読むだけでも serviceusage.services.use が要る
# （Viewer に無い。無いとバケット app_state の読み取りが 403 になる）
resource "google_project_iam_member" "infra_plan_usage" {
  project = var.project_id
  role    = "roles/serviceusage.serviceUsageConsumer"
  member  = google_service_account.infra_plan.member

  depends_on = [google_project_service.enabled]
}

# バケットの IAM（infra_plan_state・deploy_state など）を読むには storage.buckets.getIamPolicy が要る（Viewer に無い）。
# Security Reviewer は、IAM のポリシーを読むだけの役割（変更はできない）
resource "google_project_iam_member" "infra_plan_iam_reader" {
  project = var.project_id
  role    = "roles/iam.securityReviewer"
  member  = google_service_account.infra_plan.member

  depends_on = [google_project_service.enabled]
}
