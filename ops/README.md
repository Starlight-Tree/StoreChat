# 公開の手順

構成は [ADR-0010](../docs/adr/0010-publishing.md)、監視は [ADR-0011](../docs/adr/0011-monitoring.md)。
クラウドを変える操作は、中身を確かめてから、1 つずつ実行する。`<…>` は自分の値に替える。
コマンドは、どれもリポジトリのいちばん上のフォルダで実行する。

## 0. 先に用意するもの

| もの | 内容 |
|---|---|
| 道具 | gcloud・Docker・Terraform（1.17 系） |
| GCP のプロジェクト | 請求先が紐づいているもの |
| AlloyDB Express | インスタンスと、管理者（postgres）のパスワードを入れた Secret |
| Terraform の状態の置き場 | GCS のバケット |

`ops/terraform/terraform.tfvars` と `ops/terraform/backend.hcl` を、`*.example` から作る（コミットしない）。
予算の通知を作るには、`terraform.tfvars` に `billing_account_id` も入れる（入れないと、通知は作られない）。

Terraform がプロジェクトを読むのに要る Google Cloud の API を、先に有効にする。

```sh
gcloud services enable serviceusage.googleapis.com cloudresourcemanager.googleapis.com --project=<project>
```

## 1. 入れ物を作る

`image_tag` を指定しないで apply すると、Google Cloud の API の有効化・イメージの置き場・サービスアカウント・秘密の入れ物・通知先だけができる。
Terraform は、gcloud のログインを使って動かす（1 行目）。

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

残りの秘密を入れる。順に聞かれる。

```sh
ops/put-secrets.sh <project>
```

| 聞かれるもの | 入れる値 |
|---|---|
| DB の接続文字列 | 空のまま Enter |
| Claude API のキー | 自分のキー |
| デモ用ユーザーのパスワード | 8 文字以上 |
| 署名の鍵を作るか | 初回は y |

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

1 つずつ実行して、終了コードが 0 であることを確かめる（`/health` は DB を読まないので、200 でも分からない）。データを入れる Job は、約 9 分かかる。

```sh
gcloud run jobs execute storechat-migrate --region=asia-northeast1 --project=<project> --wait
gcloud run jobs execute storechat-seed --region=asia-northeast1 --project=<project> --wait
```

予測は、手元の Docker で作って入れる（数分かかる。データの最終日までの予測があれば、何もしない）。

```sh
ops/forecast.sh <project> projects/<project>/locations/asia-northeast1/clusters/<cluster>/instances/<instance>
```

## 6. 確かめる

```sh
terraform -chdir=ops/terraform output -raw web_url
```

その URL を開き、`demo@example.com` と、手順 2 で入れたデモ用ユーザーのパスワードでログインして、「月別の店舗売上を見せて」を送る。監視は、Google Cloud の画面の Monitoring →「稼働時間チェック」。

## 更新するとき

1. 手順 3 で、新しいタグのイメージを作って送る。
2. `terraform.tfvars` の `image_tag` を新しいタグに直して、plan → apply する。サービスと Job の両方が、新しいイメージになる。
3. 表の変更を反映する（変更がなければ、何も起きない）。

```sh
gcloud run jobs execute storechat-migrate --region=asia-northeast1 --project=<project> --wait
```
