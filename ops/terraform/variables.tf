variable "project_id" {
  description = "公開先の Google Cloud のプロジェクト ID"
  type        = string
}

variable "region" {
  type    = string
  default = "asia-northeast1"
}

variable "alloydb_instance_uri" {
  description = "AlloyDB のインスタンス（projects/<project>/locations/<region>/clusters/<cluster>/instances/<instance>）"
  type        = string

  validation {
    condition     = can(regex("^projects/[^/]+/locations/[^/]+/clusters/[^/]+/instances/[^/]+$", var.alloydb_instance_uri))
    error_message = "projects/…/locations/…/clusters/…/instances/… の形で渡す。"
  }
}

variable "image_tag" {
  description = "配備するイメージのタグ。null のあいだは Cloud Run を作らない（先に、置き場と秘密を作るため）"
  type        = string
  default     = null
}

variable "anthropic_model" {
  description = "チャットで使うモデル（docs/adr/0008-chat-model.md）"
  type        = string
  default     = "claude-opus-5-5"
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
