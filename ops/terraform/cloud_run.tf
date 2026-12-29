# Cloud Run の公開の設定。サービスと Job そのものは ops/terraform-app にあり、GitHub Actions が配備する
# （docs/adr/0016-deploy-from-ci.md）。

locals {
  services = var.app_deployed ? toset(["storechat-api", "storechat-web"]) : toset([])
  jobs     = var.app_deployed ? toset(["storechat-migrate", "storechat-seed", "storechat-batch", "storechat-sources", "storechat-forecast"]) : toset([])
}

resource "google_cloud_run_v2_service_iam_member" "api_public" {
  count    = var.app_deployed ? 1 : 0
  location = var.region
  name     = "storechat-api"
  role     = "roles/run.invoker"
  member   = "allUsers"
}

resource "google_cloud_run_v2_service_iam_member" "web_public" {
  count    = var.app_deployed ? 1 : 0
  location = var.region
  name     = "storechat-web"
  role     = "roles/run.invoker"
  member   = "allUsers"
}

# サービスと Job は ops/terraform-app に移した。ここでは管理をやめるだけで、消さない
removed {
  from = google_cloud_run_v2_service.api

  lifecycle {
    destroy = false
  }
}

removed {
  from = google_cloud_run_v2_service.web

  lifecycle {
    destroy = false
  }
}

removed {
  from = google_cloud_run_v2_job.migrate

  lifecycle {
    destroy = false
  }
}

removed {
  from = google_cloud_run_v2_job.seed

  lifecycle {
    destroy = false
  }
}
