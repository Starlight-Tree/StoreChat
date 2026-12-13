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
