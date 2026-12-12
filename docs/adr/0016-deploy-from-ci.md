# ADR-0016: 本番への配備は、人が承認を押したあと、GitHub Actions が行う

ステータス: Accepted（配備の順の 2〜4 は [ADR-0023](0023-build-images-before-approval.md) で置き換え） ｜ 日付: 2026-12-11 ｜ テーマ: 公開 ｜ 要件: N-07、N-09

## 決めたこと

アプリのファイルを `main` にプッシュすると、テストが通ったあと、配備が承認待ちで止まる。GitHub の画面で承認を押すと、本番に配備する。手元からは配備しない（急いで戻すときの例外は、下の「作るときの決まり」の「戻す」）。

| 順 | すること | する人 |
|---|---|---|
| 1 | `main` にプッシュする | 人 |
| 2 | テストする | GitHub Actions |
| 3 | 承認を押す | 人 |
| 4 | イメージを作る → DB の表を直す → 画面と API を入れ替える → 開けることを確かめる | GitHub Actions |

これは [ADR-0010](0010-publishing.md) の「配備」の節を置き換える。

表の 2〜4 は、[ADR-0023](0023-build-images-before-approval.md) で置き換えた。今は、イメージをテストと同時に承認の前に作り、承認のあとは送って入れ替えるだけにする。

### Terraform の定義は、2 つに分ける

| 定義 | 中身 | `apply` する人 |
|---|---|---|
| 土台 `ops/terraform/` | API の有効化、イメージの置き場、サービスアカウントと権限、秘密の入れ物、公開の設定、監視、予算、GitHub からの入り口 | 人（手元から。めったに変えない） |
| アプリ `ops/terraform-app/` | Cloud Run のサービス 2 つと Job 2 つ | GitHub Actions |

## 理由

- Google の公式の指針は、`apply` を手元ではなく、CI などの自動の仕組みで実行することを勧めている。何をいつ配備したかが残り、手元の環境に左右されない。
- 承認を残すので、「公開する操作は、人が確かめてから」は変わらない。
- 定義を分けると、GitHub に渡す権限が、アプリの入れ替えに要る分だけになる。請求先やプロジェクト全体を変える権限を渡さないので、同じプロジェクトの MixSim は変えられない。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 手元から配備する（これまでの形） | 公式の指針と違う。配備が 1 台の Mac に頼る |
| 定義を分けずに、全部を GitHub Actions で `apply` する | 請求先とプロジェクトの権限まで渡すことになる。変数を 1 つ渡し忘れると、公開の設定や予算が消える |
| 承認なしで、プッシュしたら配備する | 公開する操作は、取り消しにくい |
| サービスアカウントの鍵を GitHub に置く | 鍵は期限がなく、漏れると使われ続ける |

## 引き換え

- 定義が 2 つになる。
- `main` を書き換えて承認できる人は、本番のアプリを入れ替えられる。アプリが使う秘密にも、実質届く。
- リポジトリは公開なので、配備のログは誰でも読める。値は GitHub の秘密に入れ、ログには、何を変えるかの一覧だけを出す。
- 承認の前に、変更の一覧（`plan`）は見えない。コミットを見て承認する。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| きっかけ | `backend/`、`frontend/`、`ops/terraform-app/`、配備の手順を変えたプッシュ。文書だけのプッシュでは、配備しない |
| 認証 | Workload Identity Federation（鍵を使わず、その場限りのトークンで入る）。このリポジトリの `main` の、environment `production` のジョブだけ |
| 配備の順 | DB の表を直す Job を先に動かし、そのあと画面と API |
| 削除 | 変更の一覧に削除か作り直しがあれば、止める |
| 同時の実行 | 1 つだけ。実行中の配備は、途中で止めない |
| アプリの state | 専用のバケットに置く。MixSim と共有のバケットには、権限を付けない |
| アクション | コミットの SHA で固定する |
| 戻す | ふつうは、`git revert` をプッシュして承認する。本番が壊れていて急ぐときだけ、手元から前のリビジョンへ流し先を切り替えてよい（新しいイメージは出さない）。直したら、流し先を最新に戻す。手順は [`ops/README.md`](../../ops/README.md) |

## 出典

- [Google Cloud: Terraform の運用のベストプラクティス](https://docs.cloud.google.com/docs/terraform/best-practices/operations)（公式）
- [HashiCorp: Terraform を自動で実行する](https://developer.hashicorp.com/terraform/tutorials/automation/automate-terraform)（公式）
- [Google Cloud: デプロイ パイプラインとの Workload Identity 連携](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)（公式）
- [GitHub: デプロイと environment](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments)（公式）
