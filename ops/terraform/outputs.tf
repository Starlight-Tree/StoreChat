output "web_url" {
  description = "公開する画面の URL"
  value       = var.image_tag == null ? null : google_cloud_run_v2_service.web[0].uri
}

output "api_url" {
  value = var.image_tag == null ? null : google_cloud_run_v2_service.api[0].uri
}

output "image_registry" {
  description = "イメージを push する先"
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}
