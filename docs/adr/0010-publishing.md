# ADR-0010: 画面と API を Cloud Run に分けて置き、配備は手元から行う

ステータス: Accepted（配備の節は [ADR-0016](0016-deploy-from-ci.md)、ログインの総当たり防止の節は [ADR-0029](0029-identity-platform-login.md)、公開先のプロジェクトは [ADR-0043](0043-portfolio-project.md) で置き換え） ｜ 日付: 2026-12-11 ｜ テーマ: 公開 ｜ 要件: N-05、N-07、N-09

## 決めたこと

### 置き場所

| 部品 | 置き場所 | 開ける人 | 台数 |
|---|---|---|---|
| 画面 | Cloud Run `storechat-web` | 誰でも | 0〜2 |
| API | Cloud Run `storechat-api` | 誰でも（ログイン以外はトークンが要る） | 0〜1 |
| DB | AlloyDB Express（データベース `storechat`） | API と Job だけ | 1 |
| 秘密（接続情報・鍵） | Secret Manager | それを使うサービスだけ | － |
| イメージ | Artifact Registry | － | － |

Job は、一度だけ動かして終わるプログラム（DB に表を作る・データを入れる）。

- 公開先は、MixSim と同じ Google Cloud のプロジェクト `mixsim-app`。DB は、そこにある AlloyDB Express に、このアプリ専用のデータベースとユーザーを作る。
- 構成は Terraform に書く。データベースとユーザーだけは、スクリプト（`ops/create-db.sh`）で作る。

### 配備

この節は、[ADR-0016](0016-deploy-from-ci.md) で置き換えた。今は、人が承認を押したあと、GitHub Actions が配備する。

最初に決めた内容:

- 配備は手元から、中身を確かめてから行う。自動では配備しない。
- GitHub Actions は、テストと、型の作り直し忘れの確認だけをする。

### ログインの総当たりを防ぐ

この節は、[ADR-0029](0029-identity-platform-login.md) で置き換えた。パスワードの確認を Identity Platform に任せるため、メールアドレスごとの上限は無くなった。

同じメールアドレスで、直近 1 分の失敗が 10 回あると、次のログインを断る。失敗は、1 分たつと数から外れる。

API 全体の試行の上限（1 分に 60 回）は、[ADR-0025](0025-login-global-limit.md) で足した。

## 理由

- 使わないときは台数が 0 になり、料金がかからない。
- 請求先に紐づけられるプロジェクトの数が上限で、新しいプロジェクトを足せない。DB も、今あるものを使えば、新しく作らずに済む。
- API の台数を 1 までにすると、料金の上限が読め、ログインの失敗の回数もメモリで数えられる。
- 公開する操作は、取り消しにくい。人が確かめてから行う。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 別のプロジェクトの請求を外して、新しいプロジェクトを作る | 外されたアプリが止まる |
| 画面と API を 1 つのサービスにまとめる | 別々に直して、別々に戻せなくなる |
| API を非公開にし、画面のサーバーだけが呼べる権限を付ける | 認証が 2 重になり、設定が増える。API は、トークンで守る |
| `main` に push したら自動で配備する | 最初の公開では、確かめる手順を残したい |
| ログインの失敗を DB で数える | 台数が 1 なら、メモリで足りる |
| DB への接続を、別のプログラム（AlloyDB Auth Proxy）に中継させる | Job で、中継のプログラムがいつ終わるかを、公式の説明で確かめられなかった |

## 引き換え

- しばらく使われないと、最初の 1 回は起動を待つ。
- DB の性能と容量（20 GB まで）を MixSim と分け合う。DB が止まると、両方のアプリが止まる。
- DB は、使わなくても料金がかかることがある。
- わざと失敗を繰り返されると、そのメールアドレスは、1 分間ログインできない。
- サービスを作り直すと、失敗の回数は消える。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 秘密の値 | Terraform には入れ物だけを書く。値は、人が端末で入れる |
| サービスアカウント | 画面・API・DB の準備で分け、必要な権限だけを付ける |
| リージョン | 東京（asia-northeast1） |
| DB の準備 | 表を作る・データを入れるのは、Cloud Run の Job |
| DB への接続 | AlloyDB の Go コネクタ（API と Job のプログラムの中から、直接つなぐ） |
| 費用 | 予算の通知を設定する |

## 出典

- [Cloud Run: secrets](https://docs.cloud.google.com/run/docs/configuring/services/secrets)（公式）
- [AlloyDB Express の概要](https://docs.cloud.google.com/alloydb/docs/express-overview)（公式）
- [AlloyDB Go Connector](https://github.com/GoogleCloudPlatform/alloydb-go-connector)（公式）
- [OWASP: Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)（公式。失敗の回数を限る）
