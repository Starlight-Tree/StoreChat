# 毎日 0:00 の流れ: Cloud Scheduler → Workflows → ① 前の日の分のデータを足す → ② 集計のバッチ → ③ 予測
# （docs/adr/0089-forecast-after-batch.md・0090-daily-synthetic-data.md）。順番と待つ長さは nightly.yaml。3 つのジョブそのものは ops/terraform-app にある。

# main.tf の一覧（enabled）に足すと、プロジェクトの番号を読むのが apply のときまで延び、番号を使う別の権限
# （配備・Datastream）まで作り直しになる。別にしておく
resource "google_project_service" "workflows" {
  for_each           = toset(["workflows.googleapis.com", "workflowexecutions.googleapis.com"])
  service            = each.key
  disable_on_destroy = false
}

# 流れを動かすサービスアカウント。できるのは、3 つのジョブを動かすことと、その終わりを確かめることだけ
resource "google_service_account" "workflow" {
  account_id   = "storechat-workflow"
  display_name = "StoreChat workflow (adds a day, runs the batch, then the forecast)"
  depends_on   = [google_project_service.enabled]
}

resource "google_cloud_run_v2_job_iam_member" "workflow" {
  for_each = var.app_deployed ? toset(["storechat-sources", "storechat-batch", "storechat-forecast"]) : toset([])
  location = var.region
  name     = each.key
  role     = "roles/run.invoker"
  member   = google_service_account.workflow.member
}

# 終わりを確かめる権限は roles/run.invoker に入っていない。操作（operation）はジョブ単位では許せないので、プロジェクトに付ける（読むだけ）
resource "google_project_iam_custom_role" "workflow_wait" {
  role_id     = "storechatWorkflowWait"
  title       = "StoreChat workflow: wait for Cloud Run jobs"
  permissions = ["run.executions.get", "run.operations.get"]
  depends_on  = [google_project_service.enabled]
}

resource "google_project_iam_member" "workflow_wait" {
  project = var.project_id
  role    = google_project_iam_custom_role.workflow_wait.name
  member  = google_service_account.workflow.member
}

resource "google_workflows_workflow" "nightly" {
  count           = var.app_deployed ? 1 : 0
  name            = "storechat-nightly"
  region          = var.region
  description     = "StoreChat: 前の日の分のデータを足し、集計し、予測を作る"
  service_account = google_service_account.workflow.id
  source_contents = templatefile("${path.module}/nightly.yaml", {
    jobs = "projects/${var.project_id}/locations/${var.region}/jobs"
  })

  depends_on = [
    google_project_service.workflows,
    google_cloud_run_v2_job_iam_member.workflow,
    google_project_iam_member.workflow_wait,
  ]
}

# 定時の実行をするサービスアカウント。できるのは、上の流れを始めることと、デモのアカウントを戻すこと（identity_platform.tf）、
# ストリームの停止（source_copy.tf）だけ。料金は 1 本 月 $0.10（無料の 3 本は、同じ請求先で使用済み）
resource "google_service_account" "scheduler" {
  account_id   = "storechat-scheduler"
  display_name = "StoreChat scheduler (runs the daily batch)"
  depends_on   = [google_project_service.enabled]
}

# 例外: ワークフローを始める権限は、ワークフロー単位では付けられないので、プロジェクトに付ける
resource "google_project_iam_member" "scheduler_workflow" {
  project = var.project_id
  role    = "roles/workflows.invoker"
  member  = google_service_account.scheduler.member

  depends_on = [google_project_service.enabled]
}

# 始め方は公式の https://docs.cloud.google.com/workflows/docs/schedule-workflow
resource "google_cloud_scheduler_job" "batch_daily" {
  count     = var.app_deployed ? 1 : 0
  name      = "storechat-batch-daily"
  region    = var.region
  schedule  = "0 0 * * *"
  time_zone = "Asia/Tokyo"

  http_target {
    http_method = "POST"
    uri         = "https://workflowexecutions.googleapis.com/v1/${google_workflows_workflow.nightly[0].id}/executions"
    headers     = { "Content-Type" = "application/json" }
    body        = base64encode("{}")

    oauth_token {
      service_account_email = google_service_account.scheduler.email
    }
  }

  depends_on = [google_project_iam_member.scheduler_workflow]
}
