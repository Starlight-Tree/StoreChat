# ADR-0085: テスト用の DB と Auth エミュレーターは、テストの間だけ起動する

ステータス: Accepted ｜ 日付: 2026-12-29 ｜ テーマ: 開発環境

作者の指示（2026-12-29）で決めた。[ADR-0029](0029-identity-platform-login.md) の、テスト用のエミュレーター（`test-auth`）の置き方を置き換える。

## 決めたこと

手元のテスト用の DB（PostgreSQL）と Auth エミュレーターを、常に動くコンテナから、テストの間だけ動くプロセスに替える。

| | 前 | これから |
|---|---|---|
| テスト用の DB | コンテナ `storechat-test-db`（常に動く） | 開発コンテナの中のプロセス（テストの間だけ） |
| テスト用の Auth エミュレーター | コンテナ `storechat-test-auth`（常に動く） | 開発コンテナの中のプロセス（テストの間だけ） |
| 開発コンテナと一緒に動くコンテナ | 4 つ（`db`・`auth`・`test-db`・`test-auth`） | 2 つ（`db`・`auth`） |

- 入口は `scripts/with-test-services.sh <コマンド>`。一時の PostgreSQL と Auth エミュレーターを起動して、コマンドを実行する。コマンドが終わるか、止められると、両方を止めて、置き場を消す。
- 接続先（`TEST_DATABASE_URL`・`TEST_FIREBASE_AUTH_EMULATOR_HOST`）は、そのコマンドにだけ渡す。開発コンテナの環境変数には置かない。
- Go のテストは `cd backend && ../scripts/with-test-services.sh go test ./...`。
- `scripts/e2e.sh` は、自分で入口を通る。呼び方は変わらない。
- 画面用の Auth エミュレーター（`auth`）と、開発用の DB（`db`）は、今のまま常に動かす。
- CI は変えない。前から、実行の間だけ動く DB とエミュレーターを使っている。

## 理由

- テスト用の 2 つを使うのは、テストを流している間だけ。使わない間も、コンテナとして動き続けていた。
- 開発コンテナの中からは、Docker を操作できない（ソケットも、その代わりの入口も渡していない）。Docker を操作できる人は、ホストを root で操作できるのと同じになるため（Docker Docs）。だから、テストの始めにコンテナを起動する形は取れない。開発コンテナの中のプロセスとして起動する。
- Firebase の公式の `emulators:exec` と同じ考え。スクリプトの間だけエミュレーターを動かし、スクリプトが終わると止める。
- 道具は、ほぼ入っている。PostgreSQL のサーバー（`postgres`・`initdb`・`pg_ctl`）は、psql と同じ Nix のパッケージ（`postgresql_18`）にある。Auth エミュレーターは、Java が要らない。CI は前から、npm で入れた firebase-tools を、プロセスとして動かしている。
- 毎回、空の状態から始まる。前のテストが作ったアカウントや DB が残らない。
- 実行ごとに、別の DB とエミュレーターになる。E2E は、始めにエミュレーターの利用者を全部消す。前は、同じエミュレーターを使っていたので、同時に流した go test のアカウントも消える形だった。

2026-12-29 に、開発コンテナで測った（各 1 回）。

| 測ったもの | 所要 |
|---|---|
| 入口が DB とエミュレーターを起動して、コマンドを始めるまで | 5.2 秒 |
| `go test -count=1 ./internal/chat/`（前の形） | 36.1 秒 |
| 同じテスト（入口を通す） | 42.8 秒 |

- 起動の大半は、エミュレーター（Node のプログラム）。PostgreSQL は、`initdb` が 0.3 秒、起動が 0.1 秒だった。
- テストそのものの所要は、35.5 秒と 33.9 秒。差は、起動と片付けの分。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 今のまま（常に動くコンテナ） | 使わない間も動き続ける |
| 開発コンテナに Docker のソケット（か、その代わりの入口）を渡し、テストのたびにコンテナを起動する（Testcontainers など） | 開発コンテナの中のプログラム（AI のエージェントも）が、ホストの Docker を操作できるようになる |
| ホストの側で、テストの前後にコンテナを起動して止める（Compose の profiles など） | テストは、開発コンテナの中で流す。流すたびに、ホストでの操作が要る |
| `firebase emulators:exec` を、そのまま使う | 起動するのはエミュレーターだけ。DB の起動と片付けを、結局は別のスクリプトで包むことになる |
| テストのコード（Go の `TestMain`）から起動する | go test は、パッケージごとに別のプロセスで動くので、パッケージの数だけ起動する。Hurl と Playwright の E2E は、Go でない。`backend/` を変えると、プッシュで本番の配備が動く |
| firebase-tools を Nix で入れる | 固定している nixpkgs の版は 15.39.0 で、画面用のイメージと CI の 16.0.1 と違う。Nix の版は、nixpkgs の 1 つの時点でまとめて決まる（[ADR-0050](0050-nix-tools.md)） |
| ポートを、毎回ばらばらの番号にする | 接続先が毎回変わる。go test は、テストが読んだ環境変数が前と同じときだけ、前の結果を使い回す |
| 一時の DB を、メモリー上（`/dev/shm`）に置く | `/tmp` に置いて、ディスクへの書き出しを待たない設定にすると、テストの所要は、メモリー上に置いていた前の形と変わらなかった（上の表）。メモリーを使わずに済む |

## 引き換え

- **テストを流すたびに、起動の約 5 秒がかかる。** テストを 1 件だけ流すときも同じ。
- **`go test` をそのまま流すと、DB を使うテストは失敗する。** 入口を通す。VS Code の Go 拡張の「テストを実行」も、入口を通らない。
- **firebase-tools の版を書く場所が、3 つになる**（`scripts/tools.sh`・`.devcontainer/test-auth/Dockerfile`・`.github/actions/auth-emulator/action.yml`）。上げるときは、3 つをそろえる。
- **開発コンテナを作るときに、firebase-tools の取得が増える**（測った所要は約 2 分、大きさは 245 MB）。ボリュームに置かないので、作り直すたびに取る。
- **入口を強制終了（SIGKILL）すると、片付けが動かない。** PostgreSQL とエミュレーターが残る。
- 一時の DB は、パスワードなしでつながる。待ち受けるのは、開発コンテナの中の `127.0.0.1` だけ。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 入口 | `scripts/with-test-services.sh <コマンド...>`。終了コードは、コマンドのもの。引数が無ければ、使い方を出して 2 で終わる |
| 渡す変数 | `TEST_DATABASE_URL` と `TEST_FIREBASE_AUTH_EMULATOR_HOST`。コマンドにだけ渡す |
| DB | `initdb` で作る一時の PostgreSQL（Nix の `postgresql_18`。開発用の DB と同じ 18）。DB の名前（`storechat_test`）・時刻（UTC）・文字の並び（文字コードの順）は、前のテスト用の DB と同じ。使い捨てなので、ディスクへの書き出しを待たない（`fsync`・`synchronous_commit`・`full_page_writes` を切る） |
| Auth エミュレーター | firebase-tools 16.0.1（画面用のイメージ・CI と同じ版）。`scripts/tools.sh` が、npm で `/home/vscode/firebase-tools` に入れる。Nix の npm は `-g` の置き場に書けないので、置き場を指定する（CI と同じ形）。CI では、`scripts/tools.sh` は入れない |
| 置き場 | `/tmp` の一時フォルダー。終わったら消す |
| ポート | DB は 15432、エミュレーターは 19099 から順に、使われていない番号を探す。ふだんは、同じ番号になる。番号を選んでから待ち受けが始まるまでは、ほかの実行を待たせる（`flock`） |
| 待ち受け | `127.0.0.1` だけ |
| 止め方 | コマンドが終わったときと、止められたとき（SIGINT・SIGTERM・SIGHUP）に、コマンドとその子のプロセス・エミュレーター・PostgreSQL を止めて、置き場を消す。コマンドとエミュレーターは、別のプロセスグループで動かし、グループごと止める。5 秒で止まらなければ、強制終了する |
| `scripts/e2e.sh` | 入口を通して、自分を呼び直す。CI（環境変数 `CI` がある）と、入口の中（`WITH_TEST_SERVICES` がある）では、呼び直さない |
| 開発コンテナの定義 | `test-db`・`test-auth` のサービスと、2 つの環境変数を外す。`auth` が使うイメージ（`storechat-test-auth:local`）は、今のまま作る。作り直すまでは、古い定義のまま動く（入口は、古い環境変数を上書きする） |
| CI | 変えない |
| 自動テスト | 足さない。手元だけの道具（[ADR-0076](0076-dev-watch.md) と同じ扱い） |
| 確かめ方 | 入口を通して、go test と E2E の全件を流す。SIGINT・SIGTERM・SIGHUP で止めて、PostgreSQL とエミュレーターのプロセス・ポート・置き場が残らないことを見る。2 つ同時に流して、別の番号で起動することを見る。古い 2 つのコンテナを止めてから、もう 1 回、全件を流す |

## 出典

- [Firebase: Local Emulator Suite のインストール、設定、統合](https://firebase.google.com/docs/emulator-suite/install_and_configure)（公式。`emulators:exec` は、スクリプトが終わるとエミュレーターを止める。Java が要るのは、Realtime Database・Cloud Firestore・Cloud Storage のエミュレーター）
- [PostgreSQL Docs「Non-Durable Settings」](https://www.postgresql.org/docs/18/non-durability.html)（公式。残さなくてよいデータなら、`fsync`・`synchronous_commit`・`full_page_writes` を切ると速くなる）
- [Go: cmd/go の「Test packages」](https://pkg.go.dev/cmd/go#hdr-Test_packages)（公式。環境変数を読むテストは、その値が変わっていないときだけ、前の結果を使う）
- [Docker Docs「Docker Engine security」](https://docs.docker.com/engine/security/#docker-daemon-attack-surface)（公式。Docker のデーモンを操作できるのは、信頼できる人だけにする）
