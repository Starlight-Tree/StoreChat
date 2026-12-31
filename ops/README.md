# 公開の手順

構成は [ADR-0010](../docs/adr/0010-publishing.md)、配備は [ADR-0016](../docs/adr/0016-deploy-from-ci.md)、監視は [ADR-0011](../docs/adr/0011-monitoring.md)。

## ふだんの配備

1. 変更を `main` にプッシュする。CI が通ると、Actions の「Deploy」が承認待ちになる。
2. GitHub の画面でその実行を開き、「Review deployments」→「Approve and deploy」。

画面・API・予測のイメージは、CI を待つあいだに、承認の前に作っておく（[ADR-0023](../docs/adr/0023-build-images-before-approval.md)）。承認のあとは、作ってあるイメージを送り、DB の表の更新、画面・API・ジョブの入れ替え、開けることの確認まで、`ops/deploy.sh` がする。
配備が終わると、続けて本番の画面にテストアカウントでログインし、本物の AI に 3 問だけ聞く（[ADR-0078](../docs/adr/0078-check-after-deploy.md)）。ここで失敗しても、本番は新しい版に入れ替わっている。実行の成果物 `deploy-check` の写真を見て、戻すかを決める。
文書だけのプッシュでは、配備は始まらない。

### Cloud Run のサービスやジョブを足すコミット

配備用アカウントは、サービスやジョブを作れない。足すコミットは、承認の前に、そのコミットのフォルダで、手元から次の順に流す。`<名前>` は足すものの名前、`<種類>` はサービスなら `service`、ジョブなら `job`。

始める前に、承認待ちの古い配備を、承認か却下で片付ける。新しいものを作ったあとに古いコミットを配備すると、新しいものを消す差分になり、`ops/deploy.sh` が途中で止まる。

```sh
export GOOGLE_OAUTH_ACCESS_TOKEN="$(gcloud auth print-access-token)"
# 1. 土台の一部（サービスアカウントと、それが使う秘密・DB の権限、新しく使う API。足すもの自体の IAM は、まだ付けられない）
terraform -chdir=ops/terraform apply \
  -target=google_service_account.<名前> \
  -target='google_service_account_iam_member.deploy_act_as["<名前>"]' \
  -target=<秘密・DB の権限、新しく使う API>
# 2. 使うイメージ（api・web・forecast のどれか）を送る
gcloud auth configure-docker asia-northeast1-docker.pkg.dev
docker build --platform linux/amd64 -t asia-northeast1-docker.pkg.dev/<project>/storechat/<イメージ>:<コミット> <フォルダ>
docker push asia-northeast1-docker.pkg.dev/<project>/storechat/<イメージ>:<コミット>
# 3. 足すものだけを作る（TF_VAR_* と init は「3. サービスとジョブを作る」と同じ）
terraform -chdir=ops/terraform-app apply -target=google_cloud_run_v2_<種類>.<名前> -var image_tag=<コミット>
# 4. 土台の全部
terraform -chdir=ops/terraform apply
```

例: 予測のジョブ（`<名前>` は `forecast`、`<種類>` は `job`、`<イメージ>` は `forecast`、`<フォルダ>` は `forecaster`）の 1 で足す `-target`。

```sh
  -target='google_secret_manager_secret_iam_member.readers["storechat-database-url forecast"]' \
  -target='google_project_iam_member.database["forecast roles/alloydb.client"]' \
  -target='google_project_iam_member.database["forecast roles/serviceusage.serviceUsageConsumer"]' \
  -target=google_project_service.workflows
```

4 が途中で失敗したら、次の 0:00 までに直して流し直す。夜の実行の呼び先を変えるときは、古い呼び先の権限が先に消えるので、途中のままだと夜の集計が始まらず、失敗の知らせも届かない。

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

毎日 0:00（日本時間）に、Cloud Scheduler がワークフロー `storechat-nightly` を始め、前の日の分の[架空のデータ](#元の-db-にデータを入れる)を足し、最後の月とその前の月を集計し、[予測](#予測を手で作る)を作る。どこかが失敗したら、そこで止まる（[ADR-0089](../docs/adr/0089-forecast-after-batch.md)、[ADR-0090](../docs/adr/0090-daily-synthetic-data.md)。集計は、ジョブの既定の引数 `run -latest -lookback 1`。前の月も流す理由は [ADR-0042](../docs/adr/0042-warehouse-batch.md)、写しの流れは [ADR-0047](../docs/adr/0047-source-databases-cdc.md)）。全期間を流し直すときと、段ごとに流すときは、手元から引数を替えて実行する。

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

```sh
gcloud run jobs executions list --job=storechat-batch --region=asia-northeast1 --project=<project> --limit=5
```

## 予測を手で作る

ふだんは、夜の集計のあとに、ジョブ `storechat-forecast` が作る。データの最後の日までの予測が入っていれば、何もせずに終わる。失敗した夜は、画面が「予測ができるまで、◯/◯ 時点で出しています。」と知らせる。

```sh
# 足りなければ作る。作り直すときは --args=--force を付ける
gcloud run jobs execute storechat-forecast --region=asia-northeast1 --project=<project> --wait
# 過去の日の予測を作る（在庫の推移の、過去の発注点に使う。1 日ずつ。残るのは、いちばん新しい日から 35 日分）
gcloud run jobs execute storechat-forecast --args=--until,2026-12-01 --region=asia-northeast1 --project=<project> --wait
# 夜の流れ（前の日の分のデータを足す → 集計 → 予測）を、まとめて 1 回流す
gcloud workflows run storechat-nightly --location=asia-northeast1 --project=<project>
```

## 元の DB にデータを入れる

レジ・在庫・会員・気象のシステムの代わりに、ジョブ `storechat-sources` が、元の DB（`storechat_source`）のシステムごとのスキーマ（`pos`・`inventory`・`members`・`weather`）に、架空の明細を入れる。入れ方は 2 つ。

| 引数 | すること | 流すとき |
|---|---|---|
| `-database -daily`（ジョブの既定） | 元の DB の最後の日の次の日から、前の日までの分を足す。前からある行には触らない（[ADR-0090](../docs/adr/0090-daily-synthetic-data.md)） | 毎日 0:00 の流れの最初。失敗した夜の分は、次の夜に入る |
| `-database` | 2026-11-30 までの固定のデータを入れる（同じデータなら、行を書き換えない） | 元の DB が空のときと、表の形を変えたとき |

```sh
# 足りない日を、いま足す（足す日が無ければ、何もせずに終わる）
gcloud run jobs execute storechat-sources --region=asia-northeast1 --project=<project> --wait
# 固定のデータを入れる。12/1 からの行があると、断って終わる。その行を消してよいときだけ、--args=-database,-reset にする
gcloud run jobs execute storechat-sources --args=-database --region=asia-northeast1 --project=<project> --wait
```

まだ集計していない日が 3 つ以上の月にまたがるとき（夜の流れを長く止めていた・集計だけが失敗し続けたなど）は、足したあとに、全期間の `batch run` を 1 回流す。毎日の集計と確かめは、最後の月とその前の月だけなので、それより前の月が抜けていても、成功で終わる。
2028 年の日は、祝日と行事の日（`backend/internal/seed/` の `catalog.go`・`event.go`）と、暦の表に入れる migration を足すまで、足さずに失敗で終わる。2028 年の祝日は、内閣府が 2027 年 2 月に載せる。

## 元の DB の変更を写す形を用意する

レジ・在庫・会員・気象のシステムの DB の変更を、Datastream で BigQuery に写す形（[ADR-0047](../docs/adr/0047-source-databases-cdc.md)）。下は、新しい環境で用意するときの順。`ops/terraform` の変数 `source_database`・`source_stream` の既定は true。

| 順 | すること | 反映 |
|---|---|---|
| 0 | インスタンスのフラグ（`alloydb.logical_decoding`・`idle_replication_slot_timeout`）と、Datastream の IP の許可を入れる。**共有の DB が再起動し、MixSim も止まる** | インスタンスを持つ MixSim の `ops/alloydb/create-express.sh` |
| 1 | 土台の `source_database`: 秘密の入れ物と権限。反映したら `gcloud beta services identity create --service=datastream.googleapis.com` | 手元から `apply` |
| 2 | `ops/create-source-db.sh <project> <インスタンス URI> <postgres のパスワードの Secret 名>`: DB と利用者 | 手元 |
| 3 | アプリを配備し、`storechat-sources` を `--args=-database` で流して、元の DB にデータを入れる | プッシュ → 承認 |
| 4 | 2 のスクリプトに `replication` を付けて流す: publication とスロット。ここから変更の記録がたまるので、同じ日に 5 まで進める | 手元 |
| 5 | 土台の `source_stream`: ストリーム・定時の停止・保存の通知。ストリームを手で開始し、全件コピーが終わったら、`gcloud scheduler jobs run storechat-stream-pause` で停止する（定時の停止の確認を兼ねる）。そのあと `batch run` を 1 回流し、ストリームが停止しているのを確かめる | 手元 |

土台の `source_stream` には、`source_database_host`（インスタンスの公開 DNS）と `source_database_ca_certificate`（サーバーの根の証明書）が要る。`terraform.tfvars` と、Infra plan 用の GitHub の秘密 `SOURCE_DATABASE_HOST`・`SOURCE_DATABASE_CA_CERTIFICATE` に入れる。

やめるときは、土台の `source_stream` を false にし（保存の通知も消える）、スロットも消す（`SELECT pg_drop_replication_slot('storechat_source')`）。残すと変更の記録がたまり続ける。反映は `storechat-batch-daily` の一時停止を解くので、そのあと止め直す。

スロットが無効になったとき（2 日続けて再開できないと起きる）は、2 のスクリプトを `replication` を付けて流して作り直し、ストリームを作り直して（`terraform -chdir=ops/terraform apply -replace='google_datastream_stream.source[0]'`）、5 の順で全件を写し直す。

### 写す表を足したとき

すでに動いている環境に、写す表を足すときの順（入庫の予定は [ADR-0052](../docs/adr/0052-stock-outlook.md)。気温は、新しいスキーマ `weather` ごと足した。[ADR-0062](../docs/adr/0062-weather.md)。発注と入荷までの日数は [ADR-0066](../docs/adr/0066-order-lead-time.md)）。スロットはそのまま使えるので、作り直さない。

1. アプリを配備し、`storechat-sources` を `--args=-database,-reset` で流して、元の DB に表とデータを入れる。12/1 からの行は消えるので、続けて引数なしで流して、足し直す。
2. 上の表の 2 のスクリプトを、`replication` を付けて流す（すでにある publication に、表が足される）。
3. 土台を `apply` する（ストリームの対象に表が足される）。
4. ストリームを手で開始し、足した表の全件コピーが終わったら停止する。
5. `batch run` を 1 回流す。

## Terraform の定義

| 定義 | 中身 | `apply` する人 |
|---|---|---|
| `ops/terraform/` | API の有効化、イメージの置き場、サービスアカウントと権限、秘密の入れ物、公開の設定、監視、予算、集計の置き場（BigQuery）、用意した集計で答えられない質問を調べる AI（BigQuery の会話型分析）、変更の写し（Datastream のストリーム・定時の停止・保存の通知）、日次の実行（Cloud Scheduler と Workflows）とデモのアカウントの復元（Cloud Scheduler） | 人（手元から） |
| `ops/terraform-app/` | Cloud Run のサービスとジョブ | GitHub Actions |

土台を変えるときは、手元で中身を確かめてから反映する。`ops/terraform/` を変えてプッシュすると、Actions の「Infra plan」に差分が出る（反映はされない）。

```sh
export GOOGLE_OAUTH_ACCESS_TOKEN="$(gcloud auth print-access-token)"
terraform -chdir=ops/terraform init -backend-config=backend.hcl
terraform -chdir=ops/terraform plan
terraform -chdir=ops/terraform apply
```

## 初めて作るとき

クラウドを変える操作は、中身を確かめてから、1 つずつ実行する。`<…>` は自分の値に替える。
下の手順は、土台とアプリを作るところまで。元の DB とストリームは、5 の前に、「[元の DB の変更を写す形を用意する](#元の-db-の変更を写す形を用意する)」の順で用意する。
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
| 役割を指定する Google アカウント | `email:hq` の形。初回は必ず入れる（値が無いと、利用者を作るジョブが動かない） |
| 調べた質問を採用できる人のメールアドレス | 手順 5 で作る本部のユーザー `admin@example.com`。初回は必ず入れる（値が無いと、API が起動しない） |

### 3. サービスとジョブを作る（手元から、この 1 回だけ）

`ops/terraform-app/terraform.tfvars` を、`terraform.tfvars.example` から作る。`image_tag` は、下の `tag` の値。

```sh
tag="$(git rev-parse --short=7 HEAD)"
registry="asia-northeast1-docker.pkg.dev/<project>/storechat"
gcloud auth configure-docker asia-northeast1-docker.pkg.dev
docker build --platform linux/amd64 -t "$registry/api:$tag" backend
docker build --platform linux/amd64 -t "$registry/web:$tag" frontend
docker build --platform linux/amd64 -t "$registry/forecast:$tag" forecaster
docker push "$registry/api:$tag"
docker push "$registry/web:$tag"
docker push "$registry/forecast:$tag"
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
# レジ・在庫・会員・気象のシステムの代わりに、元の DB にデータを入れる（元の DB と Datastream の用意が済んでから）
gcloud run jobs execute storechat-sources --args=-database --region=asia-northeast1 --project=<project> --wait
# 元の DB の変更を BigQuery に写し、集計して、DB に配る（全期間。約 16 分）
gcloud run jobs execute storechat-batch --args=run --region=asia-northeast1 --project=<project> --wait
# 予測を作る
gcloud run jobs execute storechat-forecast --region=asia-northeast1 --project=<project> --wait
# 利用者を作る（店長は担当の店舗が要るので、配った後）
gcloud run jobs execute storechat-seed --args=-users-only --region=asia-northeast1 --project=<project> --wait
```

最後のジョブは、毎日 4:00 にも Cloud Scheduler の `storechat-demo-restore` が流し、公開しているアカウントのパスワードを元に戻し、覚えている設定を消す（[ADR-0077](../docs/adr/0077-remembered-answers.md)）。すぐ戻したいときは、同じコマンドを手で流す。

作るのは、本部のユーザー `admin@example.com` と、店舗 1 の店長 `manager@example.com`（パスワードは、どちらも手順 2 で入れたもの）。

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

その URL を開き、`admin@example.com` と、手順 2 で入れたデモ用ユーザーのパスワードでログインして、「月別の店舗売上を見せて」を送る。監視は、Google Cloud の画面の Monitoring →「稼働時間チェック」。
