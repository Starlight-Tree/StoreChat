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
