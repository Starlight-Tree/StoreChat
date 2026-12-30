# Cloud Run のサービス（画面と API）と、DB の準備の Job。GitHub Actions が apply する（docs/adr/0016-deploy-from-ci.md）。
# サービスアカウント・秘密の入れ物・権限・公開の設定は、土台（ops/terraform）にある。ここでは、名前で指すだけ。
# AlloyDB へは、API の中の Go のコネクタが繋ぐ（ALLOYDB_INSTANCE）。

locals {
  registry = "${var.region}-docker.pkg.dev/${var.project_id}/storechat"
  service_accounts = {
    for name in ["web", "api", "db", "batch", "sources", "forecast"] : name => "storechat-${name}@${var.project_id}.iam.gserviceaccount.com"
  }
}

resource "google_cloud_run_v2_service" "api" {
  name                = "storechat-api"
  location            = var.region
  ingress             = "INGRESS_TRAFFIC_ALL"
  deletion_protection = true

  template {
    service_account = local.service_accounts.api
    timeout         = "60s"

    # 最小は 0。ログインの失敗の数は、1 台の中で数える（利用上限は DB で数える）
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
            secret  = "storechat-database-url"
            version = "latest"
          }
        }
      }
      env {
        # ログイン（Identity Platform）の GCP プロジェクト ID（docs/adr/0029-identity-platform-login.md）。MixSim と共有
        name  = "IDENTITY_PLATFORM_PROJECT_ID"
        value = var.project_id
      }
      env {
        # ログの追跡の番号（logging.googleapis.com/trace）に使う（docs/adr/0034-modern-practices.md）
        name  = "GOOGLE_CLOUD_PROJECT"
        value = var.project_id
      }
      env {
        name = "ANTHROPIC_API_KEY"
        value_source {
          secret_key_ref {
            secret  = "storechat-anthropic-api-key"
            version = "latest"
          }
        }
      }
      # 用意した集計で答えられない質問を、BigQuery の会話型分析に調べさせる（docs/adr/0072-bigquery-fallback.md。どちらも ops/terraform が作る）
      env {
        name  = "DATA_AGENT"
        value = "projects/${var.project_id}/locations/${var.region}/dataAgents/storechat-explorer"
      }
      env {
        name  = "DATA_AGENT_SERVICE_ACCOUNT"
        value = "storechat-explorer@${var.project_id}.iam.gserviceaccount.com"
      }
      env {
        # 調べた質問を採用できる人のメールアドレス（コンマで区切る。docs/adr/0075-adopted-queries.md）
        name = "EXPLORATION_REVIEWERS"
        value_source {
          secret_key_ref {
            secret  = "storechat-exploration-reviewers"
            version = "latest"
          }
        }
      }
      # /docs の試し打ちが、公開しているデモ口座で自動でログインする（docs/adr/0022-api-docs-try-it.md）。
      # キーは画面と同じ Web 用（秘密ではない）。デモ口座のメールとパスワードは、README で公開している値
      env {
        name  = "IDENTITY_PLATFORM_API_KEY"
        value = var.identity_platform_web_api_key
      }
      env {
        name  = "DOCS_DEMO_EMAIL"
        value = "admin@example.com"
      }
      env {
        name = "DOCS_DEMO_PASSWORD"
        value_source {
          secret_key_ref {
            secret  = "storechat-demo-password"
            version = "latest"
          }
        }
      }
    }
  }
}

resource "google_cloud_run_v2_service" "web" {
  name                = "storechat-web"
  location            = var.region
  ingress             = "INGRESS_TRAFFIC_ALL"
  deletion_protection = true

  template {
    service_account = local.service_accounts.web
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
        value = google_cloud_run_v2_service.api.uri
      }
      env {
        # ログイン（Identity Platform）のブラウザー用の設定（docs/adr/0029-identity-platform-login.md）。MixSim と共有
        name  = "IDENTITY_PLATFORM_PROJECT_ID"
        value = var.project_id
      }
      env {
        # 画面の HTML に入る鍵（秘密ではない。呼べる API とリファラーは ops/terraform で絞ってある）
        name  = "IDENTITY_PLATFORM_API_KEY"
        value = var.identity_platform_web_api_key
      }
    }
  }
}

# 表を作る: gcloud run jobs execute storechat-migrate
resource "google_cloud_run_v2_job" "migrate" {
  name     = "storechat-migrate"
  location = var.region

  template {
    template {
      service_account = local.service_accounts.db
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
              secret  = "storechat-database-url"
              version = "latest"
            }
          }
        }
      }
    }
  }
}

# 明細を BigQuery に写して集計し、DB に戻して突き合わせる（docs/adr/0042-warehouse-batch.md）。
# 毎日は、ワークフロー storechat-nightly（ops/terraform の nightly.tf）が、既定の引数（run -latest -lookback 1＝最後の月と、その前の月）で動かす。
# 全期間を 1 回流す: gcloud run jobs execute storechat-batch --args=run --region=<region> --wait
# 最初の 1 回は、配備用アカウントに作る権限がないので、手元から作る（ops/README.md）
resource "google_cloud_run_v2_job" "batch" {
  name     = "storechat-batch"
  location = var.region

  template {
    template {
      service_account = local.service_accounts.batch
      max_retries     = 0
      timeout         = "3600s"

      containers {
        image   = "${local.registry}/api:${var.image_tag}"
        command = ["/batch"]
        args    = ["run", "-latest", "-lookback", "1"]

        resources {
          limits = { cpu = "1", memory = "1Gi" }
        }

        env {
          name  = "ALLOYDB_INSTANCE"
          value = var.alloydb_instance_uri
        }
        env {
          name = "DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = "storechat-database-url"
              version = "latest"
            }
          }
        }
        env {
          name  = "BIGQUERY_PROJECT_ID"
          value = var.project_id
        }
        # run は、元の DB の変更を写し、集計して、配って、確かめる（docs/adr/0047-source-databases-cdc.md）
        env {
          name  = "SOURCE_STREAM"
          value = "projects/${var.project_id}/locations/${var.region}/streams/storechat-source"
        }
        env {
          name = "SOURCE_DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = "storechat-source-reader-url"
              version = "latest"
            }
          }
        }
      }
    }
  }
}

# 予測を作って、アプリの DB に入れる（docs/adr/0089-forecast-after-batch.md）。毎日、上のバッチが成功したあとに、ワークフローが動かす。
# データの最後の日までの予測が入っていれば、何もせずに終わる。作り直す: gcloud run jobs execute storechat-forecast --args=--force --region=<region>
# 最初の 1 回は、配備用アカウントに作る権限がないので、手元から作る（ops/README.md）
resource "google_cloud_run_v2_job" "forecast" {
  name     = "storechat-forecast"
  location = var.region

  template {
    template {
      service_account = local.service_accounts.forecast
      max_retries     = 0
      timeout         = "3600s"

      containers {
        image = "${local.registry}/forecast:${var.image_tag}"

        # 置いた値。本番で 1 回流して、決め直す
        resources {
          limits = { cpu = "2", memory = "4Gi" }
        }

        env {
          name  = "ALLOYDB_INSTANCE"
          value = var.alloydb_instance_uri
        }
        env {
          name = "DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = "storechat-database-url"
              version = "latest"
            }
          }
        }
      }
    }
  }
}

# レジ・在庫・会員・気象のシステムの代わりに、4 つを、元の DB に入れる（docs/adr/0047-source-databases-cdc.md）。
# 毎日は、ワークフロー storechat-nightly の最初に、既定の引数（足りない日を、前の日まで足す）で動く（docs/adr/0090-daily-synthetic-data.md）。
# 固定のデータ（2026-11-30 まで）を入れる: gcloud run jobs execute storechat-sources --args=-database --region=<region> --wait
# 最初の 1 回は、配備用アカウントに作る権限がないので、手元から作る（ops/README.md）
resource "google_cloud_run_v2_job" "sources" {
  name     = "storechat-sources"
  location = var.region

  template {
    template {
      service_account = local.service_accounts.sources
      max_retries     = 0
      timeout         = "1800s"

      containers {
        image   = "${local.registry}/api:${var.image_tag}"
        command = ["/sources"]
        args    = ["-database", "-daily"]

        env {
          name  = "ALLOYDB_INSTANCE"
          value = var.alloydb_instance_uri
        }
        env {
          name = "SOURCE_DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = "storechat-source-writer-url"
              version = "latest"
            }
          }
        }

        # 約 570 万行をメモリ上で作る（-daily でも、商品の人気や会員の行く店を取り出すのに、同じだけ作る）
        resources {
          limits = { cpu = "1", memory = "2Gi" }
        }
      }
    }
  }
}

# 日付の表とデータの情報を入れる（表を作ったあと）: gcloud run jobs execute storechat-seed
# デモ用ユーザーは、引数 -users-only で作る。毎日 4:00 にも、Cloud Scheduler（ops/terraform）が流して、元のパスワードに戻す
resource "google_cloud_run_v2_job" "seed" {
  name     = "storechat-seed"
  location = var.region

  template {
    template {
      service_account = local.service_accounts.db
      max_retries     = 0
      timeout         = "1800s"

      containers {
        image   = "${local.registry}/api:${var.image_tag}"
        command = ["/seed"]

        # 作るのは日付の表と利用者だけ（日次のデータは、上の sources と batch が入れる）
        resources {
          limits = { cpu = "1", memory = "2Gi" }
        }

        env {
          name  = "ALLOYDB_INSTANCE"
          value = var.alloydb_instance_uri
        }
        env {
          # ログイン（Identity Platform）の GCP プロジェクト ID（docs/adr/0029-identity-platform-login.md）。MixSim と共有
          name  = "IDENTITY_PLATFORM_PROJECT_ID"
          value = var.project_id
        }
        env {
          # 役割を指定する Google アカウント（email:hq・email:manager:storeID をコンマで区切る。docs/adr/0030-open-google-login.md）
          name = "GOOGLE_LOGIN_USERS"
          value_source {
            secret_key_ref {
              secret  = "storechat-google-login-users"
              version = "latest"
            }
          }
        }
        env {
          name  = "DEMO_EMAIL"
          value = "admin@example.com"
        }
        env {
          name  = "DEMO_NAME"
          value = "Admin"
        }
        # 店長のデモ用ユーザー（担当は店舗 1）。パスワードは、デモ用ユーザーと同じ
        env {
          name  = "MANAGER_EMAIL"
          value = "manager@example.com"
        }
        env {
          name  = "MANAGER_NAME"
          value = "新宿店 店長（デモ）"
        }
        env {
          name  = "MANAGER_STORE_ID"
          value = "1"
        }
        env {
          name = "MANAGER_PASSWORD"
          value_source {
            secret_key_ref {
              secret  = "storechat-demo-password"
              version = "latest"
            }
          }
        }
        env {
          name = "DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = "storechat-database-url"
              version = "latest"
            }
          }
        }
        env {
          name = "DEMO_PASSWORD"
          value_source {
            secret_key_ref {
              secret  = "storechat-demo-password"
              version = "latest"
            }
          }
        }
      }
    }
  }
}
