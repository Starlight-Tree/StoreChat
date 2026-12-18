terraform {
  required_version = "~> 1.17"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "8.12.0"
    }
  }

  # 状態は GCS に置く。バケット名は backend.hcl で渡す（コミットしない。例は backend.hcl.example）
  backend "gcs" {
    prefix = "storechat"
  }
}

# 認証情報は書かない。短時間のトークンを、実行のときだけ環境変数 GOOGLE_OAUTH_ACCESS_TOKEN で渡す
provider "google" {
  project = var.project_id
  region  = var.region

  user_project_override = true
  billing_project       = var.project_id

  # 同じプロジェクトに MixSim も同居するので、どのアプリの部品かを示す（ADR-0043）。
  default_labels = {
    app = "storechat"
  }
}
