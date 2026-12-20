variable "project_id" {
  description = "公開先の Google Cloud のプロジェクト ID"
  type        = string
}

variable "region" {
  type    = string
  default = "asia-northeast1"
}

variable "app_deployed" {
  description = "Cloud Run のサービスと Job がもうあるか。初めて作るときだけ false にする（公開の設定・稼働チェック・配備の権限は、できたあとに付ける）"
  type        = bool
  default     = true
}

variable "alert_email" {
  description = "監視の通知先。コミットしない terraform.tfvars で渡す"
  type        = string
}

variable "billing_account_id" {
  description = "予算の通知を作る請求先アカウントの ID。null なら作らない"
  type        = string
  default     = null
  sensitive   = true
}

variable "budget_amount_jpy" {
  description = "月の予算（円）"
  type        = number
  default     = 1000
}

variable "infra_state_bucket" {
  description = "この ops/terraform 自身の状態を置く GCS バケット名（backend.hcl の bucket と同じ）。plan 専用の読み取り SA に、state ロックの書き込みだけ許す"
  type        = string
}

variable "source_database" {
  description = "元の DB（storechat_source）の接続の秘密と権限を作るか（docs/adr/0047-source-databases-cdc.md）"
  type        = bool
  default     = false
}

variable "source_stream" {
  description = "元の DB を BigQuery に写すストリーム・定時の停止・保存の通知を作るか。元の DB に publication とスロットを作ってから true にする"
  type        = bool
  default     = false

  validation {
    condition     = !var.source_stream || (var.source_database && var.source_database_host != "" && var.source_database_ca_certificate != "")
    error_message = "source_database を true にし、source_database_host と source_database_ca_certificate を渡す。"
  }
}

variable "source_database_host" {
  description = "AlloyDB のインスタンスの公開 DNS の名前（Datastream がつなぐ先）。コミットしない"
  type        = string
  default     = ""
}

variable "source_database_ca_certificate" {
  description = "インスタンスのサーバー証明書の根の証明書（PEM）。コミットしない"
  type        = string
  default     = ""
}

variable "source_cdc_password_version" {
  description = "秘密 storechat-source-cdc-password の版の番号（パスワードを替えたら上げる）"
  type        = number
  default     = 1
}

variable "alloydb_cluster_id" {
  description = "保存の使用量を見る AlloyDB のクラスタ（MixSim と共有）"
  type        = string
  default     = "mixsim-express"
}
