# 秘密の入れ物と、読めるサービスアカウント。値は Terraform に入れない（状態ファイルに残るため）。
# 値は、人が ops/put-secrets.sh で入れる。

locals {
  secrets = {
    # API・DB の準備の Job・集計のバッチ・予測が使う接続文字列。AlloyDB へはコネクタが繋ぐので、ホスト名は使わない
    "storechat-database-url" = ["api", "db", "batch", "forecast"]
    # Claude API のキー
    "storechat-anthropic-api-key" = ["api"]
    # 公開するデモ用ユーザーのパスワード。API は、/docs の試し打ちの自動ログインに使う（docs/adr/0022-api-docs-try-it.md）
    "storechat-demo-password" = ["db", "api"]
    # 役割を指定する Google アカウント（docs/adr/0030-open-google-login.md）
    "storechat-google-login-users" = ["db"]
    # 調べた質問を採用できる人のメールアドレス（docs/adr/0075-adopted-queries.md）
    "storechat-exploration-reviewers" = ["api"]
  }
  secret_members = {
    api      = google_service_account.api.member
    db       = google_service_account.db.member
    batch    = google_service_account.batch.member
    forecast = google_service_account.forecast.member
  }
  secret_bindings = merge([
    for name, readers in local.secrets : {
      for reader in readers : "${name} ${reader}" => { secret = name, member = local.secret_members[reader] }
    }
  ]...)
}

resource "google_secret_manager_secret" "app" {
  for_each  = local.secrets
  secret_id = each.key

  replication {
    auto {}
  }

  depends_on = [google_project_service.enabled]
}

resource "google_secret_manager_secret_iam_member" "readers" {
  for_each  = local.secret_bindings
  secret_id = google_secret_manager_secret.app[each.value.secret].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = each.value.member
}
