# 公開の手順

構成は [ADR-0010](../docs/adr/0010-publishing.md)、配備は [ADR-0016](../docs/adr/0016-deploy-from-ci.md)、監視は [ADR-0011](../docs/adr/0011-monitoring.md)。

## ふだんの配備

1. 変更を `main` にプッシュする。CI が通ると、Actions の「Deploy」が承認待ちになる。
2. GitHub の画面でその実行を開き、「Review deployments」→「Approve and deploy」。

画面と API のイメージは、CI を待つあいだに、承認の前に作っておく（[ADR-0023](../docs/adr/0023-build-images-before-approval.md)）。承認のあとは、作ってあるイメージを送り、DB の表の更新、画面と API の入れ替え、開けることの確認まで、`ops/deploy.sh` がする。
文書だけのプッシュでは、配備は始まらない。

### Cloud Run のサービスや Job を足すコミット

配備用アカウントは、サービスや Job を作れない。足すコミットは、承認の前に、そのコミットのフォルダで、手元から次の順に流す（下は、`storechat-pos` を足すときの形）。

```sh
export GOOGLE_OAUTH_ACCESS_TOKEN="$(gcloud auth print-access-token)"
# 1. 土台の一部（新しいサービスが使うサービスアカウントと権限。サービス自体の IAM は、まだ付けられない）
terraform -chdir=ops/terraform apply \
  -target='google_cloud_run_v2_job_iam_member.deploy["storechat-sources"]' \
  -target=google_service_account.pos \
  -target='google_service_account_iam_member.deploy_act_as["pos"]' \
  -target=google_storage_bucket_iam_member.batch_landing_pos
# 2. api のイメージを送る
gcloud auth configure-docker asia-northeast1-docker.pkg.dev
docker build --platform linux/amd64 -t asia-northeast1-docker.pkg.dev/<project>/storechat/api:<コミット> backend
docker push asia-northeast1-docker.pkg.dev/<project>/storechat/api:<コミット>
# 3. サービスだけを作る（TF_VAR_* と init は「3. サービスと Job を作る」と同じ）
terraform -chdir=ops/terraform-app apply -target=google_cloud_run_v2_service.pos -var image_tag=<コミット>
# 4. 土台の全部
terraform -chdir=ops/terraform apply
```

そのあとで、配備を承認する。

### 承認のあとにかかる時間

承認を押してから、配備のジョブが終わるまで。1 回ずつの測定で、GCP 側の時間でぶれる。

| | 時間 | 内訳 |
|---|---|---|
| イメージを承認のあとに作っていたとき（`8c6d78e`。2026-12-12） | 4 分 17 秒 | イメージを作る 2 分 17 秒、残り（準備・送る・DB の表・入れ替え・確かめる）約 2 分 |
| 承認の前に作るとき（`4648fce`。2026-12-12。[ADR-0023](../docs/adr/0023-build-images-before-approval.md)） | 2 分 29 秒 | 準備 13 秒、イメージの受け取りと読み込み 6 秒、`ops/deploy.sh`（送る・DB の表・入れ替え・確かめる）2 分 7 秒 |

イメージを作る時間（api 約 1 分 50 秒、web 約 40 秒）は、承認の前の、CI を待つあいだに入る。

## 配備を戻す

ふつうは、戻したいコミットを `git revert` してプッシュし、ふだんの配備と同じく承認する。

本番が壊れていて急ぐときだけ、手元から、前のリビジョンへ流し先を切り替えてよい（[ADR-0016](../docs/adr/0016-deploy-from-ci.md) の例外。新しいイメージは出さない）。イメージを作らず送らないので、すぐに切り替わる。

```sh
gcloud run revisions list --service=storechat-api --region=asia-northeast1 --project=<project>
gcloud run services update-traffic storechat-api --to-revisions=<前のリビジョン>=100 --region=asia-northeast1 --project=<project>
```

画面を戻すときは、`storechat-api` を `storechat-web` に替える。

切り替えたあとは、新しく配備したリビジョンにも流れない。直したコミットを配備したら、流し先を最新に戻す。配備の最後の確認は、前のリビジョンに当たっても通るので、戻したあとに本番の `/health`・`/login` を開いて確かめる。

```sh
gcloud run services update-traffic storechat-api --to-latest --region=asia-northeast1 --project=<project>
```

DB の表は戻さない。表の変更（`backend/migrations/`）は、表や列を足すだけで、消したり名前を変えたりしないので、前のコードもそのまま動く。

## 集計のバッチを手で流す

毎日 0:00（日本時間）に、Cloud Scheduler が、最後の月だけを流す（ジョブの既定の引数 `run -latest`。[ADR-0047](../docs/adr/0047-source-databases-cdc.md)）。全期間を流し直すときと、段ごとに流すときは、手元から引数を替えて実行する。

```sh
# 全期間（写す → 集計する → 配る → 確かめる。約 16 分）
gcloud run jobs execute storechat-batch --args=run --region=asia-northeast1 --project=<project> --wait
# 段ごとは sync・aggregate・deliver・check。並行の数は -workers=N（省くと 4）
gcloud run jobs execute storechat-batch --args=check --region=asia-northeast1 --project=<project> --wait
# 集計の SQL を変えたときは、集計テーブルを、DB の中で計算し直した値と突き合わせる
gcloud run jobs execute storechat-batch --args=verify --region=asia-northeast1 --project=<project> --wait
```

結果は、実行の一覧とジョブのログで見る。確認で違いが 1 つでもあれば、実行は失敗になる。
写す段（`sync`）は、止めてあるストリーム `storechat-source` を再開し、元の DB と BigQuery の件数・合計がそろったら止める。止め忘れに備えて、Cloud Scheduler の `storechat-stream-pause` が、毎日 1:30 に停止を掛ける。
ファイルの形（`source_stream` が false）のときは、`sync` の代わりに `receive`・`load-all` を使う。

```sh
gcloud run jobs executions list --job=storechat-batch --region=asia-northeast1 --project=<project> --limit=5
```

## 元の DB にデータを入れる

レジ・在庫・会員のシステムの代わりに、Job `storechat-sources` が、元の DB（`storechat_source`）のシステムごとのスキーマ（`pos`・`inventory`・`members`）に、架空の明細を入れる。データは固定なので、入れ直すのは、元の DB が空のときと、表の形を変えたときだけ（同じデータなら、行を書き換えない）。

ファイルの形（`source_database` が false）のときは、同じ Job が、在庫・会員の明細のファイルと送り状を、置き場（バケット `<project>-storechat-landing`）に出す。レジの分は、バッチが、模擬のレジ（サービス `storechat-pos`。公開しない）の API に依頼して受け取り、置き場に置く（`--args=receive`）。

```sh
gcloud run jobs execute storechat-sources --region=asia-northeast1 --project=<project> --wait
```

## 元の DB の変更を写す形に切り替える

レジ・在庫・会員のシステムの DB の変更を、Datastream で BigQuery に写す形（[ADR-0047](../docs/adr/0047-source-databases-cdc.md)）。本番は、2026-12-20 に切り替えた。下は、ファイルの形（`ops/terraform` と `ops/terraform-app` の変数 `source_database`・`source_stream` が false）から切り替えるときの順。2 つの変数の既定は true。

| 順 | すること | 反映 |
|---|---|---|
| 0 | インスタンスのフラグ（`alloydb.logical_decoding`・`idle_replication_slot_timeout`）と、Datastream の IP の許可を入れる。**共有の DB が再起動し、MixSim も止まる** | インスタンスを持つ MixSim の `ops/alloydb/create-express.sh` |
| 1 | 土台の `source_database`: 秘密の入れ物と権限。反映したら `gcloud beta services identity create --service=datastream.googleapis.com` | 手元から `apply` |
| 2 | `ops/create-source-db.sh <project> <インスタンス URI> <postgres のパスワードの Secret 名>`: DB と利用者 | 手元 |
| 3 | アプリの `source_database`: `storechat-sources` が元の DB に入れる。反映したら Job を流す | プッシュ → 承認 |
| 4 | 毎日の実行 `storechat-batch-daily` を一時停止する（消した表が、夜に作り直されないように） | 手元 |
| 5 | 2 のスクリプトに `replication` を付けて流す: publication とスロット。ここから変更の記録がたまるので、同じ日に 8 まで進める | 手元 |
| 6 | `storechat_raw_*` の明細の表 10 個を消す（置き場のファイルは残す） | 手元 |
| 7 | 土台の `source_stream`: ストリーム・定時の停止・保存の通知。ストリームを手で開始し、全件コピーが終わったら、`gcloud scheduler jobs run storechat-stream-pause` で停止する（定時の停止の確認を兼ねる） | 手元 |
| 8 | アプリの `source_stream`: バッチが `sync` を使う。`run` を 1 回流し、ストリームが停止しているのを確かめ、4 を再開する | プッシュ → 承認 |

土台の `source_stream` には、`source_database_host`（インスタンスの公開 DNS）と `source_database_ca_certificate`（サーバーの根の証明書）が要る。`terraform.tfvars` と、Infra plan 用の GitHub の秘密 `SOURCE_DATABASE_HOST`・`SOURCE_DATABASE_CA_CERTIFICATE` に入れる。

戻すとき:

- 4 より後で戻すときは、最後に `storechat-batch-daily` を再開する。
- 6 より後で戻すときは、`source_stream` を false にしたうえで、Datastream が作った表を消してから `batch run` を流す（ファイルの形は月で区切った表に載せるので、残っていると失敗する）。
- やめるときは、スロットも消す（`SELECT pg_drop_replication_slot('storechat_source')`）。残すと変更の記録がたまり続ける。

スロットが無効になったとき（2 日続けて再開できないと起きる）は、2 のスクリプトを `replication` を付けて流して作り直し、ストリームを作り直して（`terraform -chdir=ops/terraform apply -replace='google_datastream_stream.source[0]'`）、6 と 7 の順で全件を写し直す。

## Terraform の定義

| 定義 | 中身 | `apply` する人 |
|---|---|---|
| `ops/terraform/` | API の有効化、イメージの置き場、サービスアカウントと権限、秘密の入れ物、公開の設定、監視、予算、集計の置き場（BigQuery）、変更の写し（Datastream のストリーム・定時の停止・保存の通知）、ファイルの置き場（Cloud Storage）、日次の実行（Cloud Scheduler） | 人（手元から） |
| `ops/terraform-app/` | Cloud Run のサービスと Job | GitHub Actions |

土台を変えるときは、手元で中身を確かめてから反映する。`ops/terraform/` を変えてプッシュすると、Actions の「Infra plan」に差分が出る（反映はされない）。

```sh
export GOOGLE_OAUTH_ACCESS_TOKEN="$(gcloud auth print-access-token)"
terraform -chdir=ops/terraform init -backend-config=backend.hcl
terraform -chdir=ops/terraform plan
terraform -chdir=ops/terraform apply
```

## 初めて作るとき

クラウドを変える操作は、中身を確かめてから、1 つずつ実行する。`<…>` は自分の値に替える。
下の手順は、ファイルの形のもの。`ops/terraform` と `ops/terraform-app` の変数 `source_database`・`source_stream` を false にして作り、そのあとで「[元の DB の変更を写す形に切り替える](#元の-db-の変更を写す形に切り替える)」の順に進める。
コマンドは、どれもリポジトリのいちばん上のフォルダで実行する。

### 0. 先に用意するもの

| もの | 内容 |
|---|---|
| 道具 | gcloud・gh・Docker・Terraform（1.17 系） |
| GCP のプロジェクト | 請求先が紐づいているもの |
| AlloyDB Express | インスタンスと、管理者（postgres）のパスワードを入れた Secret |
| Terraform の状態の置き場 | GCS のバケット（土台用。アプリ用は、手順 1 が作る） |
| Workload Identity プール | `github` という名前のもの。無ければ `gcloud iam workload-identity-pools create github --location=global --project=<project>` |

`ops/terraform/terraform.tfvars` と `ops/terraform/backend.hcl` を、`*.example` から作る（コミットしない）。
予算の通知を作るには、`terraform.tfvars` に `billing_account_id` も入れる（入れないと、通知は作られない）。
`ops/terraform/ci.tf` の、リポジトリと持ち主の ID、`github_subject` の持ち主とリポジトリの名前を、自分のものに替える（`gh api repos/<owner>/<repo>/actions/oidc/customization/sub` の `sub_claim_prefix` に合わせる）。

Terraform がプロジェクトを読むのに要る Google Cloud の API を、先に有効にする。

```sh
gcloud services enable serviceusage.googleapis.com cloudresourcemanager.googleapis.com --project=<project>
```

### 1. 入れ物を作る

`app_deployed=false` で、サービスができる前に作れるものだけを作る。

```sh
export GOOGLE_OAUTH_ACCESS_TOKEN="$(gcloud auth print-access-token)"
terraform -chdir=ops/terraform init -backend-config=backend.hcl
terraform -chdir=ops/terraform apply -var app_deployed=false
```

### 2. DB を作り、秘密を入れる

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

### 3. サービスと Job を作る（手元から、この 1 回だけ）

`ops/terraform-app/terraform.tfvars` を、`terraform.tfvars.example` から作る。`image_tag` は、下の `tag` の値。

```sh
tag="$(git rev-parse --short=7 HEAD)"
registry="asia-northeast1-docker.pkg.dev/<project>/storechat"
gcloud auth configure-docker asia-northeast1-docker.pkg.dev
docker build --platform linux/amd64 -t "$registry/api:$tag" backend
docker build --platform linux/amd64 -t "$registry/web:$tag" frontend
docker push "$registry/api:$tag"
docker push "$registry/web:$tag"
terraform -chdir=ops/terraform-app init -backend-config="bucket=<project>-storechat-app-tfstate"
terraform -chdir=ops/terraform-app apply
```

### 4. 公開する

土台をもう一度反映する。公開の設定、稼働チェック、配備の権限が付く。

```sh
terraform -chdir=ops/terraform apply
```

### 5. 表とデータを入れる

1 つずつ、上から順に実行して、終了コードが 0 であることを確かめる（`/health` は DB を読まないので、200 でも分からない）。

```sh
# 表を作る
gcloud run jobs execute storechat-migrate --region=asia-northeast1 --project=<project> --wait
# 日付の表とデータの情報を入れる
gcloud run jobs execute storechat-seed --region=asia-northeast1 --project=<project> --wait
# 在庫・会員のシステムの代わりに、置き場にファイルを出す
gcloud run jobs execute storechat-sources --region=asia-northeast1 --project=<project> --wait
# レジから受け取り、BigQuery に載せて集計し、DB に配る（全期間。数分かかる）
gcloud run jobs execute storechat-batch --args=run --region=asia-northeast1 --project=<project> --wait
# 利用者を作る（店長は担当の店舗が要るので、配った後）
gcloud run jobs execute storechat-seed --args=-users-only --region=asia-northeast1 --project=<project> --wait
```

最後の Job は、本部のユーザー `demo@example.com` と、店舗 1 の店長 `manager@example.com` を作る（パスワードは、どちらも手順 2 で入れたもの）。

予測は、手元の Docker で作って入れる（数分かかる。データの最終日までの予測があれば、何もしない）。

```sh
ops/forecast.sh <project> projects/<project>/locations/asia-northeast1/clusters/<cluster>/instances/<instance>
```

### 6. GitHub から配備できるようにする

environment `production` を作り（承認する人は自分、使えるのは `main` だけ）、秘密を 4 つ入れる。

```sh
repo=<owner>/<repo>
gh api -X PUT "repos/$repo/environments/production" --input - <<EOF
{"reviewers":[{"type":"User","id":$(gh api user --jq .id)}],"prevent_self_review":false,
 "deployment_branch_policy":{"protected_branches":false,"custom_branch_policies":true}}
EOF
gh api -X POST "repos/$repo/environments/production/deployment-branch-policies" -f name=main

gh secret set GCP_PROJECT_ID --env production --repo "$repo" --body "<project>"
gh secret set ALLOYDB_INSTANCE_URI --env production --repo "$repo" --body "projects/<project>/locations/asia-northeast1/clusters/<cluster>/instances/<instance>"
gh secret set GCP_WIF_PROVIDER --env production --repo "$repo" --body "$(terraform -chdir=ops/terraform output -raw github_wif_provider)"
gh secret set GCP_SERVICE_ACCOUNT --env production --repo "$repo" --body "$(terraform -chdir=ops/terraform output -raw deploy_service_account)"
```

### 7. 確かめる

```sh
terraform -chdir=ops/terraform output -raw web_url
```

その URL を開き、`demo@example.com` と、手順 2 で入れたデモ用ユーザーのパスワードでログインして、「月別の店舗売上を見せて」を送る。監視は、Google Cloud の画面の Monitoring →「稼働時間チェック」。
