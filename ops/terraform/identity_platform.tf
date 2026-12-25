# 画面のログイン（Identity Platform）は、MixSim と GCP プロジェクトを共有する（docs/adr/0029-identity-platform-login.md）。
# 流れ: ブラウザーの Firebase SDK が Google か、テスト用のメール・パスワードでログインする → 画面のサーバーは ID トークンを中継するだけ（ADR-0002 のまま）→
# API（storechat-api）が、Admin SDK で ID トークンを確かめ、セッション Cookie（8 時間）を作る。DB 準備の Job（storechat-db）は、
# テスト用アカウントを Admin SDK で作る（cmd/seed）。
#
# ここで作らない: Identity Platform の設定そのもの（承認済みドメイン・ログインの方法）と、Google の OAuth クライアント。
# 持ち主は MixSim の ops/terraform/identity_platform.tf。StoreChat の画面の URL を承認済みドメインへ足すのは、
# MixSim 側の別途の apply が要る（この repo からは変えられない）。

# Web 用の API キー。ブラウザーの SDK が Identity Platform の API を呼ぶときに付ける（画面の HTML に入る＝秘密ではない）。
# 盗まれても使いみちを狭くするため、呼べる API を 2 つに、呼べるサイトを StoreChat の画面に絞る。
resource "google_apikeys_key" "web" {
  name         = "storechat-web-login"
  display_name = "StoreChat web login (Identity Platform)"

  restrictions {
    api_targets {
      service = "identitytoolkit.googleapis.com"
    }
    api_targets {
      service = "securetoken.googleapis.com"
    }
    browser_key_restrictions {
      allowed_referrers = concat(
        # <プロジェクト ID>.firebaseapp.com は、Google ログインのポップアップが戻ってくる認証ハンドラーのページ（MixSim 側が持つ）。
        # そのページ自身がこのキーで Identity Platform を呼ぶので、ここにも要る。
        ["http://localhost:3700/*", "http://localhost:13000/*", "https://${var.project_id}.firebaseapp.com/*"],
        # API の /docs（試し打ち）が、デモ口座で自動でログインするために、API の URL も要る（docs/adr/0022-api-docs-try-it.md）
        var.app_deployed ? [for name in ["web", "api"] : "${data.google_cloud_run_v2_service.app[name].uri}/*"] : [],
      )
    }
  }

  depends_on = [google_project_service.enabled]
}

# セッション Cookie を作る権限（firebaseauth.users.createSession）だけを持つ役割。MixSim がすでに作った役割を、API の
# サービスアカウントにも付ける（同じ GCP プロジェクトの、プロジェクト全体の役割なので、ここから付けられる）。
resource "google_project_iam_member" "api_session_cookie" {
  project = var.project_id
  role    = "projects/${var.project_id}/roles/mixsimSessionCookieCreator"
  member  = google_service_account.api.member
}

# テスト用アカウント（README のデモ・店長）を作る権限。削除は含めない（最小限）。DB 準備の Job だけに付ける。
resource "google_project_iam_custom_role" "test_account_manager" {
  role_id     = "storechatTestAccountManager"
  title       = "StoreChat test account manager"
  description = "Create and update the Identity Platform test accounts (storechat-seed)"
  permissions = ["firebaseauth.users.create", "firebaseauth.users.update", "firebaseauth.users.get"]

  depends_on = [google_project_service.enabled]
}

resource "google_project_iam_member" "db_test_accounts" {
  project = var.project_id
  role    = google_project_iam_custom_role.test_account_manager.name
  member  = google_service_account.db.member
}

# 公開しているデモと店長のパスワードを、毎日 4:00 に、元の値に戻す。
# 利用者が自分でパスワードを変えることは、Identity Platform の設定では止められないため（docs/adr/0029-identity-platform-login.md）。
# Job は storechat-seed のまま、引数だけ -users-only に替える（引数を替えて動かすには、run.invoker でなくこの役割が要る）。
resource "google_cloud_run_v2_job_iam_member" "demo_restore" {
  count    = var.app_deployed ? 1 : 0
  location = var.region
  name     = "storechat-seed"
  role     = "roles/run.jobsExecutorWithOverrides"
  member   = google_service_account.scheduler.member
}

resource "google_cloud_scheduler_job" "demo_restore" {
  count     = var.app_deployed ? 1 : 0
  name      = "storechat-demo-restore"
  region    = var.region
  schedule  = "0 4 * * *"
  time_zone = "Asia/Tokyo"

  http_target {
    http_method = "POST"
    uri         = "https://run.googleapis.com/v2/projects/${var.project_id}/locations/${var.region}/jobs/storechat-seed:run"
    headers     = { "Content-Type" = "application/json" }
    body        = base64encode(jsonencode({ overrides = { containerOverrides = [{ args = ["-users-only"] }] } }))

    oauth_token {
      service_account_email = google_service_account.scheduler.email
    }
  }

  depends_on = [google_cloud_run_v2_job_iam_member.demo_restore]
}
