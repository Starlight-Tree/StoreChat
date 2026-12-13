output "web_url" {
  description = "公開する画面の URL"
  value       = var.app_deployed ? data.google_cloud_run_v2_service.app["web"].uri : null
}

output "api_url" {
  value = var.app_deployed ? data.google_cloud_run_v2_service.app["api"].uri : null
}

output "image_registry" {
  description = "イメージを push する先"
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}

# GitHub の environment production に、秘密として入れる値
output "github_wif_provider" {
  description = "秘密 GCP_WIF_PROVIDER の値"
  value       = google_iam_workload_identity_pool_provider.github.name
}

output "deploy_service_account" {
  description = "秘密 GCP_SERVICE_ACCOUNT の値"
  value       = google_service_account.deploy.email
}

# GitHub の repository secrets に入れる値（environment は使わない。承認は要らない読み取り専用のため）
output "infra_plan_wif_provider" {
  description = "秘密 GCP_INFRA_PLAN_WIF_PROVIDER の値"
  value       = google_iam_workload_identity_pool_provider.github_infra_plan.name
}

output "infra_plan_service_account" {
  description = "秘密 GCP_INFRA_PLAN_SERVICE_ACCOUNT の値"
  value       = google_service_account.infra_plan.email
}

# GitHub の environment production に、秘密として入れる値（秘密ではないが、画面のサービスへ ops/terraform-app が渡す値なので同じ経路で運ぶ）
output "web_login_api_key" {
  description = "秘密 IDENTITY_PLATFORM_WEB_API_KEY の値"
  value       = google_apikeys_key.web.key_string
  sensitive   = true
}
