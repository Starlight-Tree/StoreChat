output "web_url" {
  description = "公開する画面の URL"
  value       = google_cloud_run_v2_service.web.uri
}

output "api_url" {
  value = google_cloud_run_v2_service.api.uri
}
