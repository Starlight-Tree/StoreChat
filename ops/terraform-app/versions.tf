terraform {
  required_version = "~> 1.17"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "8.12.0"
    }
  }

  # 状態は、このアプリ専用のバケットに置く（バケットは ops/terraform が作る）。
  # バケット名は、init のときに -backend-config="bucket=<project>-storechat-app-tfstate" で渡す
  backend "gcs" {
    prefix = "app"
  }
}

# 認証情報は書かない。GitHub Actions では、Workload Identity Federation の短時間のトークンが使われる
provider "google" {
  project = var.project_id
  region  = var.region

  # 同じプロジェクトに MixSim も同居するので、どのアプリの部品かを示す（ADR-0043）。
  default_labels = {
    app = "storechat"
  }
}
