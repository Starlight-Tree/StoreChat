# 公開の手順

構成は [ADR-0010](../docs/adr/0010-publishing.md)、監視は [ADR-0011](../docs/adr/0011-monitoring.md)。
クラウドを変える操作は、中身を確かめてから、1 つずつ実行する。`<…>` は自分の値に替える。

## 0. 先に用意するもの

| もの | 内容 |
|---|---|
| GCP のプロジェクト | 請求先が紐づいているもの |
| AlloyDB Express | インスタンスと、このアプリ用の DB・ユーザー |
| Terraform の状態の置き場 | GCS のバケット |

`terraform/terraform.tfvars` と `terraform/backend.hcl` を、`*.example` から作る（コミットしない）。

## 1. 入れ物を作る

`image_tag` を指定しないで apply すると、API の有効化・イメージの置き場・サービスアカウント・秘密の入れ物・通知先だけができる。

```sh
cd ops/terraform
export GOOGLE_OAUTH_ACCESS_TOKEN="$(gcloud auth print-access-token)"
terraform init -backend-config=backend.hcl
terraform plan
terraform apply
```

## 2. 秘密を入れる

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
terraform output -raw web_url
```

その URL でログインして「月別の店舗売上を見せて」を送る。監視は、Google Cloud の画面の Monitoring → 稼働時間チェック。

## 更新するとき

手順 3 のあと、イメージだけを替える。

```sh
gcloud run deploy storechat-api --image="$registry/api:$tag" --region=asia-northeast1 --project=<project>
gcloud run deploy storechat-web --image="$registry/web:$tag" --region=asia-northeast1 --project=<project>
```

`terraform.tfvars` の `image_tag` も同じタグに直す（次の apply で戻らないように）。
