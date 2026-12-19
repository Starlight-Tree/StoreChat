# ADR の INDEX

| No. | 決めたこと | テーマ | ステータス | 日付 |
|---|---|---|---|---|
| [0001](0001-development-approach.md) | MVP を先に動かし、テストと ADR を先に書く | 開発の進め方 | Accepted | 2026-12-09 |
| [0002](0002-architecture.md) | 画面・API・DB・AI に分け、ブラウザは API を直接呼ばない | 構成 | Accepted | 2026-12-10 |
| [0003](0003-database.md) | 集計の SQL は先に用意し、AI には書かせない | DB | Accepted | 2026-12-10 |
| [0004](0004-api-spec.md) | API の仕様は openapi.yaml だけに書き、型はそこから作る | API 仕様の正 | Accepted | 2026-12-10 |
| [0005](0005-testing.md) | 判断は単体テスト、つながりは E2E、AI の答えは採点で確かめる | テスト方針 | Accepted | 2026-12-10 |
| [0006](0006-synthetic-data.md) | データは、乱数の種を固定して、毎回同じものを作る | データの作り方 | Accepted | 2026-12-10 |
| [0007](0007-authentication.md) | ログインの証明は期限つきのトークンにし、ブラウザのプログラムに渡さない | 認証方式 | Superseded（0029 で置き換え） | 2026-12-10 |
| [0008](0008-chat-model.md) | AI には使う集計を選ばせるだけにし、モデルは Claude Opus 5.5 にする | AI の使い方 | Accepted（モデルは 0038 で置き換え） | 2026-12-11 |
| [0009](0009-usage-limits.md) | 利用上限は日本時間の 1 日で数え、超えたら AI を呼ばずに断る | 利用上限 | Accepted | 2026-12-11 |
| [0010](0010-publishing.md) | 画面と API を Cloud Run に分けて置き、配備は手元から行う | 公開 | Accepted（配備は 0016、ログインの総当たり防止は 0029、公開先のプロジェクトは 0043 で置き換え） | 2026-12-11 |
| [0011](0011-monitoring.md) | 5 分ごとに画面と API を開いて確かめ、失敗が続いたらメールする | 監視 | Accepted | 2026-12-11 |
| [0012](0012-forecasting.md) | 予測は Python の LightGBM でまとめて作り、API は DB から読んで返す | 予測の方法 | Accepted | 2026-12-11 |
| [0013](0013-conversation.md) | 「どう計算した？」は、直前の答えの条件を DB に残して、API が説明する | 会話の続き | Accepted | 2026-12-11 |
| [0014](0014-roles.md) | 店長には担当の店舗だけを集計し、絞り込みは API がする | 見える範囲 | Accepted | 2026-12-11 |
| [0015](0015-conversation-history.md) | 返した答えを DB に残し、過去の会話はそのまま出す | 会話の履歴 | Accepted | 2026-12-11 |
| [0016](0016-deploy-from-ci.md) | 本番への配備は、人が承認を押したあと、GitHub Actions が行う | 公開 | Accepted（配備の順の 2〜4 は 0023 で置き換え） | 2026-12-11 |
| [0017](0017-document-roles.md) | 何を作るかは PRD、どう作るかは Design Doc に 1 枚ずつまとめ、細かい表は別の文書に置く | 文書の役割 | Accepted | 2026-12-12 |
| [0018](0018-docs-site.md) | docs/ の文書と API 仕様を、Web サイトにして公開する | ドキュメントサイト | Accepted | 2026-12-12 |
| [0019](0019-guide-mode.md) | ガイドは、選んだ条件から AI を呼ばずに結果を返し、利用上限に数えない | ガイド | Accepted（回数の上限は 0028 で足した） | 2026-12-12 |
| [0020](0020-next-suggestions.md) | 答えのあとに、次に聞けることを 3 つまで出し、押すとガイドの条件で答える | 次の質問の候補 | Accepted（断り・聞き返しの候補は 0037 で変えた） | 2026-12-12 |
| [0021](0021-named-filter.md) | 質問が名指しした店舗・地域・カテゴリで絞れない集計は、答えずに断る | 答えの正しさ | Accepted | 2026-12-12 |
| [0022](0022-api-docs-try-it.md) | API 自身が、試し打ちのできる API 仕様のページを出す | ドキュメントサイト | Accepted | 2026-12-12 |
| [0023](0023-build-images-before-approval.md) | 配備のイメージは、テストと同時に承認の前に作り、承認のあとは送って入れ替えるだけにする | 公開 | Accepted | 2026-12-12 |
| [0024](0024-result-row-limit.md) | 売上の集計は、結果が 5,000 行を超えるときは、答えずに、期間か分け方を絞るよう伝える | 応答の大きさ | Accepted | 2026-12-12 |
| [0025](0025-login-global-limit.md) | ログインは、メールアドレスごとの上限に加えて、API 全体でも 1 分に 60 回までにする | 認証方式 | Accepted（理由の根拠が 0029 で古くなった） | 2026-12-12 |
| [0026](0026-question-log-retention.md) | 質問の記録は、90 日たったら消す | データの扱い | Accepted | 2026-12-12 |
| [0027](0027-follow-up-context.md) | 続きの質問には、直前の質問と選んだ集計を AI に渡して、変えたところだけ差し替えさせる | 会話の続き | Accepted（案内の行の扱いは 0037 で足した） | 2026-12-12 |
| [0028](0028-guide-daily-limit.md) | ガイドの答えは、1 人 1 日 100 回までにし、超えたら記録せずに断る | 利用上限 | Accepted（全体の上限は 0030 で足した） | 2026-12-12 |
| [0029](0029-identity-platform-login.md) | ログインを Identity Platform（Google と、デモ用のメール・パスワード）にし、人を確かめるのは API だけにする | 認証方式 | Accepted（Google でログインできる人は 0030 で置き換え） | 2026-12-13 |
| [0030](0030-open-google-login.md) | Google のログインは、だれでもでき、初回のログインで本部のユーザーとして登録する | 認証方式 | Accepted | 2026-12-13 |
| [0031](0031-backend-layers.md) | backend の構成を domain・usecase・adapter の 3 層にし、依存を外から中へだけ向ける | 構成 | Superseded（0032 で置き換え） | 2026-12-14 |
| [0032](0032-feature-modules.md) | backend を機能ごとに分け、機能のルートに型と規則、実装を依存先ごとの子フォルダに置く | 構成 | Accepted（入口の扱いは 0033 で置き換え） | 2026-12-14 |
| [0033](0033-feature-entrances.md) | API の入口（http）を機能ごとに持たせ、`internal/http` は組み立てだけにする | 構成 | Accepted | 2026-12-14 |
| [0034](0034-modern-practices.md) | ログを構造化し、API の返事を契約から型で守り、機能ごとに AI への指示を置く | 構成 | Accepted | 2026-12-14 |
| [0035](0035-example-row.md) | 空の画面の質問の例は、横 1 行に並べて、手で送る | 質問の例 | Accepted | 2026-12-14 |
| [0036](0036-gemini-local.md) | 手元で動かすときは、質問の読み取りに Gemini の無料枠を使えるようにする | 手元の AI | Accepted | 2026-12-14 |
| [0037](0037-guided-replies.md) | あいさつ・お礼・使い方の質問には、断らずに固定の案内を返し、断りの文には聞けることを入れる | 会話の案内 | Accepted | 2026-12-14 |
| [0038](0038-chat-model-haiku.md) | チャットのモデルを Claude Haiku 5.5 にする | AI の使い方 | Accepted | 2026-12-14 |
| [0039](0039-conversation-exploration.md) | 会話の自然さは、AI が演じる利用者と AI の審査役で調べる | テスト方針 | Accepted | 2026-12-14 |
| [0040](0040-tailwind-shadcn.md) | 画面の見た目は部品ごとのクラスで書き、操作の部品はコードを取り込んで使う | 画面の作り方 | Accepted（会話とグラフは 0041 で置き換え） | 2026-12-14 |
| [0041](0041-shadcn-chat-and-chart.md) | 会話とグラフも、shadcn/ui の部品で作る | 画面の作り方 | Accepted | 2026-12-14 |
| [0042](0042-warehouse-batch.md) | データを毎日 BigQuery に写して中で集計し、結果を DB に戻して画面で見せる | 集計の基盤 | Accepted（置き場のプロジェクトは 0043 で置き換え） | 2026-12-18 |
| [0043](0043-portfolio-project.md) | 本番の置き場所を、アプリの名前でない共有のプロジェクト `portfolio-apps-2026` に移す | 公開 | Accepted | 2026-12-19 |
| [0044](0044-report-summary-line.md) | レポートの数字の上に、決まった型で作った要点を 1 行出す。AI は呼ばない | レポートの見せ方 | Accepted | 2026-12-19 |
