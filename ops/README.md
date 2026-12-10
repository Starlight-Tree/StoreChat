# 公開の手順

構成は [ADR-0010](../docs/adr/0010-publishing.md)、監視は [ADR-0011](../docs/adr/0011-monitoring.md)。
クラウドを変える操作は、中身を確かめてから、1 つずつ実行する。`<…>` は自分の値に替える。
コマンドは、どれもリポジトリのいちばん上のフォルダで実行する。

## 0. 先に用意するもの

| もの | 内容 |
|---|---|
| GCP のプロジェクト | 請求先が紐づいているもの |
| AlloyDB Express | インスタンスと、管理者（postgres）のパスワードを入れた Secret |
| Terraform の状態の置き場 | GCS のバケット |

`ops/terraform/terraform.tfvars` と `ops/terraform/backend.hcl` を、`*.example` から作る（コミットしない）。
予算の通知を作るには、`terraform.tfvars` に `billing_account_id` も入れる（入れないと、通知は作られない）。

Terraform がプロジェクトを読むのに要る API を、先に有効にする。

```sh
gcloud services enable serviceusage.googleapis.com cloudresourcemanager.googleapis.com --project=<project>
```

## 1. 入れ物を作る

`image_tag` を指定しないで apply すると、API の有効化・イメージの置き場・サービスアカウント・秘密の入れ物・通知先だけができる。

```sh
export GOOGLE_OAUTH_ACCESS_TOKEN="$(gcloud auth print-access-token)"
terraform -chdir=ops/terraform init -backend-config=backend.hcl
terraform -chdir=ops/terraform plan
terraform -chdir=ops/terraform apply
```

## 2. DB を作り、秘密を入れる

DB とユーザーを作る。接続文字列は、このスクリプトが Secret に入れる。

```sh
ops/create-db.sh <project> projects/<project>/locations/asia-northeast1/clusters/<cluster>/instances/<instance> <postgres のパスワードの Secret 名>
```

残りの秘密を入れる（接続文字列は、空のまま Enter）。

```sh
ops/put-secrets.sh <project>
```

## 3. イメージを作って送る

```sh
tag="$(git rev-parse --short HEAD)"
registry="asia-northeast1-docker.pkg.dev/<project>/storechat"
gcloud auth configure-docker asia-northeast1-docker.pkg.dev
docker build --platform linux/amd64 -t "$registry/api:$tag" backend
docker build --platform linux/amd64 -t "$registry/web:$tag" frontend
docker push "$registry/api:$tag"
docker push "$registry/web:$tag"
```

## 4. 公開する

`terraform.tfvars` に `image_tag = "<タグ>"` を足して、もう一度 plan → apply。画面・API・Job・稼働チェックができる。

## 5. 表とデータを入れる

```sh
gcloud run jobs execute storechat-migrate --region=asia-northeast1 --project=<project> --wait
gcloud run jobs execute storechat-seed --region=asia-northeast1 --project=<project> --wait
```

## 6. 確かめる

```sh
terraform -chdir=ops/terraform output -raw web_url
```

その URL でログインして「月別の店舗売上を見せて」を送る。監視は、Google Cloud の画面の Monitoring → 稼働時間チェック。

## 更新するとき

1. 手順 3 で、新しいタグのイメージを作って送る。
2. `terraform.tfvars` の `image_tag` を新しいタグに直して、plan → apply する。サービスと Job の両方が、新しいイメージになる。
3. 表の変更を反映する（変更がなければ、何も起きない）。

```sh
gcloud run jobs execute storechat-migrate --region=asia-northeast1 --project=<project> --wait
```
