# Cloud Run のサービス（画面と API）と、DB の準備の Job。image_tag を渡すまで作らない。
# AlloyDB へは、API の中の Go のコネクタが繋ぐ（ALLOYDB_INSTANCE）。

locals {
  create   = var.image_tag == null ? 0 : 1
  registry = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}"
}

resource "google_cloud_run_v2_service" "api" {
  count               = local.create
  name                = "storechat-api"
  location            = var.region
  ingress             = "INGRESS_TRAFFIC_ALL"
  deletion_protection = true

  template {
    service_account = google_service_account.api.email
    timeout         = "60s"

    # 最小は 0。利用上限とログインの失敗の数は、1 台の中で数える
    scaling {
      max_instance_count = 1
    }

    containers {
      image = "${local.registry}/api:${var.image_tag}"

      ports {
        container_port = 8080
      }

      resources {
        limits            = { cpu = "1", memory = "512Mi" }
        cpu_idle          = true
        startup_cpu_boost = true
      }

      startup_probe {
        period_seconds    = 2
        failure_threshold = 30
        http_get {
          path = "/health"
        }
      }

      env {
        name  = "ALLOYDB_INSTANCE"
        value = var.alloydb_instance_uri
      }
      env {
        name  = "ANTHROPIC_MODEL"
        value = var.anthropic_model
      }
      env {
        name = "DATABASE_URL"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.app["storechat-database-url"].secret_id
            version = "latest"
          }
        }
      }
      env {
        name = "JWT_SECRET"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.app["storechat-jwt-secret"].secret_id
            version = "latest"
          }
        }
      }
      env {
        name = "ANTHROPIC_API_KEY"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.app["storechat-anthropic-api-key"].secret_id
            version = "latest"
          }
        }
      }
    }
  }

  depends_on = [google_secret_manager_secret_iam_member.readers, google_project_iam_member.database]
}

resource "google_cloud_run_v2_service" "web" {
  count               = local.create
  name                = "storechat-web"
  location            = var.region
  ingress             = "INGRESS_TRAFFIC_ALL"
  deletion_protection = true

  template {
    service_account = google_service_account.web.email
    timeout         = "60s"

    scaling {
      max_instance_count = 2
    }

    containers {
      image = "${local.registry}/web:${var.image_tag}"

      ports {
        container_port = 8080
      }

      resources {
        limits            = { cpu = "1", memory = "512Mi" }
        cpu_idle          = true
        startup_cpu_boost = true
      }

      # 画面のサーバーが中継する先は、この URL だけ
      env {
        name  = "API_URL"
        value = google_cloud_run_v2_service.api[0].uri
      }
    }
  }
}

resource "google_cloud_run_v2_service_iam_member" "api_public" {
  count    = local.create
  location = var.region
  name     = google_cloud_run_v2_service.api[0].name
  role     = "roles/run.invoker"
  member   = "allUsers"
}

resource "google_cloud_run_v2_service_iam_member" "web_public" {
  count    = local.create
  location = var.region
  name     = google_cloud_run_v2_service.web[0].name
  role     = "roles/run.invoker"
  member   = "allUsers"
}

# 表を作る: gcloud run jobs execute storechat-migrate
resource "google_cloud_run_v2_job" "migrate" {
  count    = local.create
  name     = "storechat-migrate"
  location = var.region

  template {
    template {
      service_account = google_service_account.db.email
      max_retries     = 0

      containers {
        image   = "${local.registry}/api:${var.image_tag}"
        command = ["/migrate"]

        env {
          name  = "ALLOYDB_INSTANCE"
          value = var.alloydb_instance_uri
        }
        env {
          name = "DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.app["storechat-database-url"].secret_id
              version = "latest"
            }
          }
        }
      }
    }
  }

  depends_on = [google_secret_manager_secret_iam_member.readers, google_project_iam_member.database]
}

# データとデモ用ユーザーを入れる（表を作ったあと）: gcloud run jobs execute storechat-seed
resource "google_cloud_run_v2_job" "seed" {
  count    = local.create
  name     = "storechat-seed"
  location = var.region

  template {
    template {
      service_account = google_service_account.db.email
      max_retries     = 0
      timeout         = "1800s"

      containers {
        image   = "${local.registry}/api:${var.image_tag}"
        command = ["/seed"]

        # 約 570 万行をメモリ上で作る
        resources {
          limits = { cpu = "1", memory = "2Gi" }
        }

        env {
          name  = "ALLOYDB_INSTANCE"
          value = var.alloydb_instance_uri
        }
        env {
          name  = "DEMO_EMAIL"
          value = "demo@example.com"
        }
        env {
          name = "DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.app["storechat-database-url"].secret_id
              version = "latest"
            }
          }
        }
        env {
          name = "DEMO_PASSWORD"
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.app["storechat-demo-password"].secret_id
              version = "latest"
            }
          }
        }
      }
    }
  }

  depends_on = [google_secret_manager_secret_iam_member.readers, google_project_iam_member.database]
}
