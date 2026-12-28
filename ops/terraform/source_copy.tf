# レジ・在庫・会員のシステムの DB（storechat_source）の変更を、Datastream で BigQuery に写すための土台
# （docs/adr/0047-source-databases-cdc.md）。2 段で作る。
#   source_database: 接続の秘密の入れ物と、元の DB にデータを入れるジョブ（storechat-sources）が DB につなぐ権限
#   source_stream:   Datastream の接続とストリーム、バッチの権限、定時の停止、保存の使用量の通知
# 2 段目は、元の DB に publication とスロットができてから（ops/create-source-db.sh … replication）。
# DB のフラグ（alloydb.logical_decoding・idle_replication_slot_timeout）と許可 IP は、インスタンスを持つ MixSim の
# ops/alloydb/create-express.sh で変える（AlloyDB Express は Terraform の対象外）。

locals {
  source_stream_name = "storechat-source" # ops/terraform-app の SOURCE_STREAM と同じ名前
  source_secrets = var.source_database ? toset([
    "storechat-source-writer-url",   # データを入れるジョブが書く
    "storechat-source-reader-url",   # バッチが読んで、BigQuery と比べる
    "storechat-source-cdc-password", # Datastream が変更を読む
  ]) : toset([])
  datastream_agent = "serviceAccount:service-${data.google_project.this.number}@gcp-sa-datastream.iam.gserviceaccount.com"
  # 写す表。システムの名前のスキーマごと（backend/internal/warehouse/tables.go と同じ 16 個）
  source_tables = {
    pos       = ["sales_daily", "hourly_sales", "store_daily", "stores", "products", "categories", "regions"]
    inventory = ["inventory_daily", "delivery_schedules", "purchase_orders", "lead_times", "event_dates", "event_products"]
    members   = ["member_visits", "members"]
    weather   = ["weather_daily"]
  }
}

resource "google_project_service" "datastream" {
  count              = var.source_database ? 1 : 0
  service            = "datastream.googleapis.com"
  disable_on_destroy = false
}

# 秘密の値は Terraform に入れない。ops/create-source-db.sh が入れる
resource "google_secret_manager_secret" "source" {
  for_each  = local.source_secrets
  secret_id = each.key

  replication {
    auto {}
  }

  depends_on = [google_project_service.enabled]
}

resource "google_secret_manager_secret_iam_member" "source_writer" {
  count     = var.source_database ? 1 : 0
  secret_id = google_secret_manager_secret.source["storechat-source-writer-url"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.sources.member
}

resource "google_secret_manager_secret_iam_member" "source_reader" {
  count     = var.source_database ? 1 : 0
  secret_id = google_secret_manager_secret.source["storechat-source-reader-url"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.batch.member
}

# データを入れるジョブも、AlloyDB のコネクタでつなぐ
resource "google_project_iam_member" "source_database" {
  for_each = var.source_database ? toset(local.database_roles) : toset([])
  project  = var.project_id
  role     = each.value
  member   = google_service_account.sources.member

  depends_on = [google_project_service.enabled]
}

# gcloud beta services identity create で作ったサービス用アカウントには、役割が自動で付かないことがある
resource "google_project_iam_member" "datastream_agent" {
  count   = var.source_stream ? 1 : 0
  project = var.project_id
  role    = "roles/datastream.serviceAgent"
  member  = local.datastream_agent

  depends_on = [google_project_service.datastream]
}

resource "google_secret_manager_secret_iam_member" "source_datastream" {
  count     = var.source_stream ? 1 : 0
  secret_id = google_secret_manager_secret.source["storechat-source-cdc-password"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = local.datastream_agent
}

resource "google_datastream_connection_profile" "source" {
  count                 = var.source_stream ? 1 : 0
  location              = var.region
  connection_profile_id = "storechat-source"
  display_name          = "StoreChat source databases"

  # 接続は、公開 DNS と、Datastream の固定の IP だけの許可。パスワードは秘密を指すので、状態ファイルに残らない
  postgresql_profile {
    hostname                       = var.source_database_host
    port                           = 5432
    username                       = "storechat_source_cdc"
    database                       = "storechat_source"
    secret_manager_stored_password = "projects/${data.google_project.this.number}/secrets/storechat-source-cdc-password/versions/${var.source_cdc_password_version}"

    ssl_config {
      server_verification {
        ca_certificate = var.source_database_ca_certificate
      }
    }
  }

  depends_on = [google_project_iam_member.datastream_agent, google_secret_manager_secret_iam_member.source_datastream]

  # CA 証明書は API が返さない（入力だけ）ので、比べると毎回作り直しになる。証明書を変えるときは -replace で作り直す
  lifecycle {
    ignore_changes = [postgresql_profile[0].ssl_config]
  }
}

resource "google_datastream_connection_profile" "warehouse" {
  count                 = var.source_stream ? 1 : 0
  location              = var.region
  connection_profile_id = "storechat-warehouse"
  display_name          = "StoreChat BigQuery"

  bigquery_profile {}

  depends_on = [google_project_iam_member.datastream_agent]
}

resource "google_datastream_stream" "source" {
  count        = var.source_stream ? 1 : 0
  location     = var.region
  stream_id    = local.source_stream_name
  display_name = "StoreChat source to BigQuery"
  # 作るときは動かさない。再開と停止は、バッチ（batch sync）がする
  desired_state = "NOT_STARTED"

  source_config {
    source_connection_profile = google_datastream_connection_profile.source[0].id

    postgresql_source_config {
      publication      = "storechat_source"
      replication_slot = "storechat_source"

      include_objects {
        dynamic "postgresql_schemas" {
          for_each = local.source_tables
          content {
            schema = postgresql_schemas.key
            dynamic "postgresql_tables" {
              for_each = postgresql_schemas.value
              content {
                table = postgresql_tables.value
              }
            }
          }
        }
      }
    }
  }

  # データセットは storechat_raw_<スキーマ>（warehouse.tf のものと同じ名前）。問い合わせで最新が見えるように、待ち時間は 0。
  # 接頭辞とスキーマ名の間に _ は足されないので、接頭辞の方に付ける
  destination_config {
    destination_connection_profile = google_datastream_connection_profile.warehouse[0].id

    bigquery_destination_config {
      data_freshness = "0s"
      merge {}

      source_hierarchy_datasets {
        dataset_template {
          location          = var.region
          dataset_id_prefix = "storechat_raw_"
        }
      }
    }
  }

  backfill_all {}

  lifecycle {
    ignore_changes = [desired_state]
  }

  depends_on = [google_bigquery_dataset.warehouse]
}

# ストリームの状態を読む・変える権限だけ。使うのは、バッチと、定時の停止
resource "google_project_iam_custom_role" "stream_control" {
  count   = var.source_stream ? 1 : 0
  role_id = "storechatStreamControl"
  title   = "StoreChat: pause and resume the copy stream"
  # 状態の変更は patch（update）。開始・再開・停止には別の権限もあり、要るかが文書で分からないので付ける
  permissions = [
    "datastream.streams.get",
    "datastream.streams.update",
    "datastream.streams.start",
    "datastream.streams.pause",
    "datastream.streams.resume",
  ]
  depends_on = [google_project_service.datastream]
}

resource "google_project_iam_member" "stream_control" {
  for_each = var.source_stream ? {
    batch     = google_service_account.batch.member
    scheduler = google_service_account.scheduler.member
  } : {}
  project = var.project_id
  role    = google_project_iam_custom_role.stream_control[0].name
  member  = each.value
}

# 安全策: バッチが停止できずに終わっても、毎日 1:30（バッチは 0:00 開始で、長くて 1 時間）に停止を掛ける。
# 動いたままだと、元の DB が眠らず、費用が出続ける
resource "google_cloud_scheduler_job" "stream_pause" {
  count     = var.source_stream ? 1 : 0
  name      = "storechat-stream-pause"
  region    = var.region
  schedule  = "30 1 * * *"
  time_zone = "Asia/Tokyo"

  http_target {
    http_method = "PATCH"
    uri         = "https://datastream.googleapis.com/v1/projects/${var.project_id}/locations/${var.region}/streams/${local.source_stream_name}?updateMask=state"
    headers     = { "Content-Type" = "application/json" }
    body        = base64encode(jsonencode({ state = "PAUSED" }))

    oauth_token {
      service_account_email = google_service_account.scheduler.email
    }
  }

  depends_on = [google_datastream_stream.source, google_project_iam_member.stream_control]
}

# 停止中は、変更の記録（WAL）がたまる（1 日で最大約 4.6 GB）。ディスクが埋まると、同じクラスタの MixSim も書けなくなる。
# 通常は 1.5 GB ほど＋1 日分の WAL なので、8 GB を超えたら、再開が失敗し続けている（スロットの無効は 2 日後）。
# ただし、この指標が WAL を数えるかは未確認（試験の 20 分の停止では増えなかった）。WAL の歯止めの主は、idle_replication_slot_timeout
resource "google_monitoring_alert_policy" "database_storage" {
  count        = var.source_stream ? 1 : 0
  display_name = "AlloyDB の保存が 8 GB を超えた"
  combiner     = "OR"

  conditions {
    display_name = "クラスタの保存の使用量"

    condition_threshold {
      filter = join(" AND ", [
        "metric.type = \"alloydb.googleapis.com/cluster/storage/usage\"",
        "resource.type = \"alloydb.googleapis.com/Cluster\"",
        "resource.labels.cluster_id = \"${var.alloydb_cluster_id}\"",
      ])
      comparison      = "COMPARISON_GT"
      threshold_value = 8000000000
      duration        = "0s"

      aggregations {
        alignment_period   = "3600s"
        per_series_aligner = "ALIGN_MAX"
      }
    }
  }

  notification_channels = [google_monitoring_notification_channel.email.id]
}
