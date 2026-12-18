# ADR-0043: 本番の置き場所を、アプリの名前でない共有のプロジェクト `portfolio-apps-2026` に移す

ステータス: Accepted ｜ 日付: 2026-12-19 ｜ テーマ: 公開 ｜ 要件: N-05、N-07、N-09

[ADR-0010](0010-publishing.md) の「置き場所」の節のうち、公開先のプロジェクト（`mixsim-app`）を置き換える。部品の分け方・台数・配備の流れ（[ADR-0016](0016-deploy-from-ci.md)・[ADR-0023](0023-build-images-before-approval.md)）は変えない。

## 決めたこと

本番を、Google Cloud のプロジェクト `mixsim-app` から、新しく作る `portfolio-apps-2026`（表示名 Portfolio）に移す。`portfolio-apps-2026` は、専用のプロジェクトを持たないアプリの置き場で、MixSim も同じプロジェクトに移る。ID の第 1 候補の `portfolio-2026` と、`portfolio-2027` は、ほかで使われていて取れなかった（2026-12-19）。

| こと | 今 | 移したあと |
|---|---|---|
| プロジェクト | `mixsim-app` | `portfolio-apps-2026` |
| ログインの仕組み（Identity Platform）と DB（AlloyDB Express） | MixSim と分け合う | 変えない（MixSim と分け合う。設定の持ち主も MixSim のまま） |
| 部品の名前（`storechat-*`） | － | 変えない |
| 公開の URL | `storechat-web-6mle2qyxsa-an.a.run.app` | 変わる（URL にプロジェクトごとの文字列が入るため） |
| 本番のデータ | － | 移さずに、migrate と seed で作り直す。集計はバッチで入れ直す |

- 移す順は、MixSim が共有の部品（ログインの仕組み・GitHub からのログインのプール・DB）を作る → StoreChat の土台 → 配備 → 確かめる → 古いプロジェクトの請求先の紐づけを外す。
- Google でログインした人の登録と、質問の記録は引き継がない。次に Google でログインしたとき、もう一度登録される（[ADR-0030](0030-open-google-login.md)）。

## 理由

- プロジェクト ID は、作ったあとは変えられない。StoreChat の本番が `mixsim-app` にあると、コマンド・設定・文書を読む人が、MixSim を触っていると読み違える。Google のログインの窓にも、`mixsim-app.firebaseapp.com` が出る。
- 複数のアプリが使う物は共有のプロジェクトに置き、名前はアプリではなく用途で付ける（Google の基盤の設計例の考え方）。
- 請求先アカウントに紐づけられるプロジェクトの数は上限のまま（ADR-0010 の理由）。AI 用の 2 つのプロジェクトを 1 つにまとめて枠を空けるので、上限を増やす申請は要らない。
- 本番のデータは架空で、乱数の種を固定して作る（[ADR-0006](0006-synthetic-data.md)）。作り直せば同じものができる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 表示名だけを変える | ID は変わらず、コマンドと設定に `mixsim-app` が残る |
| StoreChat だけの専用のプロジェクトを作る | 請求先の枠がもう 1 つ要る。ログインの仕組みと DB を、MixSim と別に持つことになる |
| 請求先のプロジェクトの数の上限を増やす申請をする | 支払いを求められることがある。待つ時間もかかる |
| 本番のデータを移す（DB の写しと、ログインの利用者の書き出し） | 手順が増える。データは作り直せる |
| ID を `prj-p-portfolio-xxxx` の形にする | 大きな組織で、たくさんのプロジェクトを並べるための付け方。個人のアカウントでは記号が余計 |

## 引き換え

- 公開の URL が変わる。古い URL は、古いプロジェクトの請求先の紐づけを外すと開けなくなる。
- 移す間（数日）は DB が 2 つになり、保存の料金が重なる。移したあとの料金は今と同じ。
- Google でログインしていた人の質問の記録が消える（記録は、もともと 90 日で消す。[ADR-0026](0026-question-log-retention.md)）。

## 作るときの決まり

| 場所 | 決まり |
|---|---|
| Terraform | `project_id` を変えるだけにする。部品の名前・設定は変えない。状態のバケットは、新しいプロジェクトに作る |
| Secret | 古いプロジェクトの値を、表示せずにパイプで写す。デモのパスワードは、本人が端末で入れる |
| GitHub | 変数（`GCP_PROJECT_ID`・`GCP_TFSTATE_BUCKET`・`GCP_INFRA_PLAN_WIF_PROVIDER`・`GCP_INFRA_PLAN_SERVICE_ACCOUNT`）を新しい値にする |
| 確かめること | ログイン（Google・デモ）・チャット・集計のページ・API の `/docs`・外形の確認・毎日のバッチ |
| 文書 | README（2 つ）・GitHub の About・文書サイトの URL、`ops/README.md`、`mixsim-app` と書いた箇所を直す。ADR-0010 のステータスに「公開先のプロジェクトは 0043 で置き換え」と足す |
| 古いプロジェクト | 新しい本番を確かめてから、請求先の紐づけを外す。消すかは、別に決める |
| ラベル（2026-12-19 に追記） | MixSim と同じプロジェクトにあるので、どのアプリの部品かを、Terraform の provider の `default_labels` で示す。StoreChat は `app=storechat`、MixSim は `app=mixsim`、共用の AlloyDB は `app=shared`。キーは `app` の 1 つだけ |
| 予算と上限（2026-12-19 に追記） | 通知の予算はプロジェクト全体で 1 つ（MixSim の Terraform の `mixsim`、¥2,000）。Cloud Run には、止める上限（スペンドキャップ `portfolio-run-cap`、月 ¥1,000）がある。届くと StoreChat と MixSim の Cloud Run が両方、翌月まで止まる |

## 出典

- [Google Cloud: プロジェクトの作成と管理](https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects?hl=ja)（プロジェクト ID は作ったあと変えられない。表示名は変えられる）
- [Google Cloud: 組織の構成（基盤の設計例）](https://docs.cloud.google.com/architecture/security-foundations/organization-structure)（共有の資源を置くプロジェクト）
- [Google Cloud: AlloyDB の料金](https://cloud.google.com/alloydb/pricing)（Express の料金と無料枠）
- [Google Cloud: ラベルのベストプラクティス](https://docs.cloud.google.com/resource-manager/docs/best-practices-labels)（キーは少なく決め、費用の見方に合わせる）
- [Google Cloud: スペンドキャップの予算の管理](https://docs.cloud.google.com/billing/docs/how-to/budgets-spend-caps)（1 つのプロジェクトの 1 つのサービスに、月ごとにかかる。届くとそのサービスが止まる）
