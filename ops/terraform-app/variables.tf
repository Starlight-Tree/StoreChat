variable "project_id" {
  description = "公開先の Google Cloud のプロジェクト ID"
  type        = string

  validation {
    condition     = var.project_id != ""
    error_message = "空にしない。"
  }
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

# 既定値を置かない。渡し忘れたら、エラーで止まる
variable "image_tag" {
  description = "配備するイメージのタグ（コミットの短い SHA）"
  type        = string

  validation {
    condition     = can(regex("^[0-9a-f]{7,40}$", var.image_tag))
    error_message = "コミットの SHA を渡す。"
  }
}

variable "anthropic_model" {
  description = "チャットで使うモデル（docs/adr/0008-chat-model.md）"
  type        = string
  default     = "claude-opus-5-5"
}
