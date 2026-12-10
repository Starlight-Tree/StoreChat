# ロードマップ

店舗の売上・在庫・顧客データを、月・時間帯・地域・店舗・商品別に会話で分析し、需要予測も答えるアプリ。答えの根拠は、グラフと表で示す。予測の評価は、Kaggle の M5 Forecasting（売上）と Instacart Market Basket Analysis（顧客）を参考にする。

進め方は ADR 駆動 + TDD（詳細は「開発方針」）。まず、ログインして、文章の質問 1 つに答える最小の流れ（MVP）を通し、そこへ機能を足す。**MVP の画面が動くのは 4-10、公開と監視まで終わるのは 4-12。** 必須要素と各ドキュメントの対応ステップは、「品質ゲート」の表にある。

## 開発フロー

<table>
<tr>
<th nowrap>No.</th>
<th nowrap>Phase</th>
<th>ゴール</th>
</tr>
<tr>
<td nowrap>1</td>
<td nowrap>企画</td>
<td>何を作るか・誰のためかが決まり、進め方とリポジトリが整っている</td>
</tr>
<tr>
<td nowrap>2</td>
<td nowrap>要件定義</td>
<td>何ができればよいかが、機能・非機能・質問で決まっている</td>
</tr>
<tr>
<td nowrap>3</td>
<td nowrap>設計</td>
<td>どう作るかが、画面のモック・設計書・ADR・OpenAPI で決まっている</td>
</tr>
<tr>
<td nowrap>4</td>
<td nowrap>MVP 開発</td>
<td>ログインして、文章の質問 1 つに答えるアプリが、公開 URL で動き、監視されている</td>
</tr>
<tr>
<td nowrap>5</td>
<td nowrap>機能拡張</td>
<td>質問カタログ全体・需要予測・予測のグラフ・チャット画面がそろう</td>
</tr>
<tr>
<td nowrap>6</td>
<td nowrap>レビューと仕上げ</td>
<td>レビュー指摘の消化と README まで終わり、自分の言葉で説明できる</td>
</tr>
</table>

## 前提条件

<table>
<tr>
<th nowrap>項目</th>
<th width="480">条件</th>
<th nowrap>対象ステップ</th>
</tr>
<tr>
<td nowrap>利用者</td>
<td>店長と本部の分析担当</td>
<td nowrap>2-2</td>
</tr>
<tr>
<td nowrap>データ</td>
<td>データは全部合成する（M5 は規約により使わない）。顧客は架空で、個人情報は含めない</td>
<td nowrap>3-3、3-7、4-4</td>
</tr>
<tr>
<td nowrap>予測</td>
<td>商品×店舗の日次売上を 28 日先まで。評価は M5 に倣い、時系列で分割し、ベースラインと比べる</td>
<td nowrap>5-2、5-3</td>
</tr>
<tr>
<td nowrap>認証</td>
<td>ログインしたユーザーだけが API を使える（トークン認証）</td>
<td nowrap>3-7</td>
</tr>
<tr>
<td nowrap>公開</td>
<td>公開する。公開先は Cloud Run（GCP）、監視は Cloud Monitoring</td>
<td nowrap>4-11、4-12</td>
</tr>
<tr>
<td nowrap>リポジトリ名</td>
<td><code>StoreChat</code></td>
<td nowrap>1-2</td>
</tr>
</table>

## 技術スタック

<table>
<tr>
<th nowrap>分類</th>
<th width="480">技術</th>
<th nowrap>対象ステップ</th>
</tr>
<tr>
<td nowrap>フロント</td>
<td>Next.js、React、TypeScript</td>
<td nowrap>3-6、3-7</td>
</tr>
<tr>
<td nowrap>バックエンド</td>
<td>Go、Gin</td>
<td nowrap>3-7</td>
</tr>
<tr>
<td nowrap>認証</td>
<td>トークン認証（Go で署名したトークンを発行・検証。署名鍵は <code>.env</code>）</td>
<td nowrap>3-7、4-5</td>
</tr>
<tr>
<td nowrap>DB</td>
<td>PostgreSQL</td>
<td nowrap>3-4、4-3</td>
</tr>
<tr>
<td nowrap>LLM</td>
<td>Claude API</td>
<td nowrap>4-8</td>
</tr>
<tr>
<td nowrap>公開</td>
<td>GCP の Cloud Run（画面と API）。イメージは Artifact Registry、秘密は Secret Manager</td>
<td nowrap>4-11</td>
</tr>
<tr>
<td nowrap>インフラ・CI</td>
<td>Terraform、GitHub Actions</td>
<td nowrap>4-11</td>
</tr>
<tr>
<td nowrap>監視</td>
<td>Cloud Monitoring（稼働チェックとアラート）</td>
<td nowrap>4-12</td>
</tr>
<tr>
<td nowrap>開発環境</td>
<td>Docker、devcontainer（Go、PostgreSQL、Hurl、Playwright）</td>
<td nowrap>4-1</td>
</tr>
<tr>
<td nowrap>API 仕様</td>
<td>OpenAPI</td>
<td nowrap>3-8</td>
</tr>
<tr>
<td nowrap>テスト</td>
<td>Hurl（API の E2E）、go test（単体）、Playwright（画面の E2E）</td>
<td nowrap>4-2</td>
</tr>
<tr>
<td nowrap>LLM の評価</td>
<td>evals（自作）</td>
<td nowrap>4-7</td>
</tr>
</table>

## 開発方針（TDD・ADR）

<table>
<tr>
<th nowrap>項目</th>
<th>ルール</th>
</tr>
<tr>
<td nowrap>開発手法</td>
<td>MVP（ログイン＋文章の質問 1 つ）を先に動かし、そこへ機能を足す。1 つ作るごとに、動かして確かめる</td>
</tr>
<tr>
<td nowrap>作業の単位</td>
<td>Issue を 1 つ選んで進め、終わったら閉じる。粒度は「1 つ終わったら、動くものが少し増える」くらい</td>
</tr>
<tr>
<td nowrap>AI との分担</td>
<td>コードとテストは AI が書く。人は、要件、ADR、テストが仕様として正しいか、重要ケース（認証、断る仕様）を判断する。実装中は、AI にテストを変えさせない</td>
</tr>
<tr>
<td nowrap>決定の記録</td>
<td>各ステップに入る前に、ADR で決定を書く（Decision First）。作業中の判断も、別の選択肢があり、あとで「なぜそうしたか」を聞かれそうなものだけ、その都度 ADR に残す（INDEX も更新する）</td>
</tr>
<tr>
<td nowrap>TDD の 1 サイクル</td>
<td>1 サイクルは、テストリストの 1 件。E2E を Red にし、単体テストを Red にし、実装して、つないで Green にし、必要なら Refactor する（テストが通ったまま整える。不要なら飛ばす）。全部のテストを先に書かず、1 件ずつ進める。テストは実装より先に、別のコミットにして、Red を確かめる（履歴に順番が残る）。テストリスト（3-9）は書いて終わりにせず、作業中に見つけたケースを足す</td>
</tr>
<tr>
<td nowrap>TDD の対象</td>
<td>決まった入出力の部分（認証・集計・予測・指標）だけを TDD にする。API は Hurl（E2E）と go test（単体）、画面は主要な流れだけ Playwright で確かめる。LLM の回答は TDD にせず、evals で見る</td>
</tr>
</table>

## Phase 1 企画

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>Step</th>
<th width="38%">内容</th>
<th width="26%">完了条件</th>
<th width="16%">成果物</th>
<th nowrap align="center">完了</th>
</tr>
<tr>
<td nowrap>1-1</td>
<td nowrap>ロードマップ</td>
<td>全体をフェーズとステップに分け、各ステップの内容・完了条件・成果物を並べる。必須要素と合格基準がどのステップに入るかを確かめる。前提条件を確定する</td>
<td>全ステップに完了条件がある。必須要素がすべてどこかのステップに入っている</td>
<td><a href="roadmap.md"><code>docs/roadmap.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-2</td>
<td nowrap>コンセプト</td>
<td>何を作るか。テーマ（店舗分析チャット）、アプリ名とリポジトリ名（どちらも StoreChat）、ひとことの説明、解決したい困りごと</td>
<td>「誰の、どんな困りごとを、何で解決するアプリか」を 1 文で言える</td>
<td><a href="plan.md"><code>docs/plan.md</code></a> の冒頭</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-3</td>
<td nowrap>リポジトリ</td>
<td>GitHub に Public のリポジトリを作る（名前は 1-2 で決めたもの）。文書と、最小限の README・LICENSE を push する</td>
<td>リポジトリが公開され、文書・README・LICENSE が push されている</td>
<td>GitHub のリポジトリ、README、LICENSE</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-4</td>
<td nowrap>企画書</td>
<td>目的、ターゲット（利用者）、提供価値。データの方針（題材・出どころ・項目・粒度）。予測の定義（何を・どの粒度・何日先まで、評価の指標）</td>
<td>目的・利用者・提供価値・データ方針・予測の定義が書けている</td>
<td><a href="plan.md"><code>docs/plan.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-5</td>
<td nowrap>開発方針<br>(TDD・ADR)</td>
<td>ADR-0001（開発手法、AI との分担、決定の記録、TDD の進め方を、自分の言葉で書く。使う道具と TDD の対象は、3-7 のテスト方針の ADR で決める）。<code>AGENTS.md</code>（AI はテストを変えない、実装前に ADR・要件の受入条件・OpenAPI を読む、TDD の 1 サイクル＝テストリスト 1 件で Red → Green → 必要なら Refactor、テストを先にコミットして Red を確かめる）</td>
<td>ADR-0001 が Accepted。<code>AGENTS.md</code> に TDD の規則がある</td>
<td>ADR-0001、<code>AGENTS.md</code></td>
<td nowrap align="center">☑</td>
</tr>
</table>

## Phase 2 要件定義

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>Step</th>
<th width="38%">内容</th>
<th width="26%">完了条件</th>
<th width="16%">成果物</th>
<th nowrap align="center">完了</th>
</tr>
<tr>
<td nowrap>2-1</td>
<td nowrap>ヒアリング</td>
<td>利用者（店長、本部の分析担当）の今の仕事を聞く。どのデータを、どの道具で、どう見ているか。困っていること。聞ける相手がいなければ、小売の分析業務の公開情報（M5・Instacart の解説、記事）で代える</td>
<td>ヒアリングの記録がある（相手と日付、または参照元）</td>
<td><a href="hearing.md"><code>docs/hearing.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-2</td>
<td nowrap>ペルソナ</td>
<td>1〜2 人。役割、困りごと、普段見ているデータ。ヒアリング（2-1）を根拠にする。前提条件の「店長と本部の分析担当」を、ここで具体的にする</td>
<td>ペルソナごとに、役割・困りごと・見ているデータが書けている</td>
<td><a href="persona.md"><code>docs/persona.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-3</td>
<td nowrap>ユーザーシナリオ</td>
<td>ペルソナが、いつ、何を知りたくて、どう操作し、何が分かるか。2〜3 本</td>
<td>ペルソナごとにシナリオが 1 本以上ある</td>
<td><a href="persona.md"><code>docs/persona.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-4</td>
<td nowrap>業務フロー</td>
<td>利用者の仕事の流れを、図（draw.io など）にする。今の流れ（データを集める、見る、判断する）と、アプリを使ったあとの流れ。シナリオの各場面が、流れのどこかを示す</td>
<td>今の流れとアプリ後の流れの図がある。機能一覧に出す機能が、図から拾える</td>
<td><a href="flow.md"><code>docs/flow.md</code></a>、図</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-5</td>
<td nowrap>機能一覧</td>
<td>シナリオと業務フローから機能要件を 1 機能ずつ並べ、MVP の範囲を ✓ で示す。MVP の機能には、受入条件（具体例）を付ける</td>
<td>MVP の範囲が決まっている。MVP の機能に受入条件がある</td>
<td><a href="requirements.md"><code>docs/requirements.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-6</td>
<td nowrap>非機能要件</td>
<td>正確さ、応答時間、LLM の費用上限、認証、公開範囲、データの扱い</td>
<td>非機能要件が書けている</td>
<td><a href="requirements.md"><code>docs/requirements.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-7</td>
<td nowrap>質問カタログ</td>
<td>シナリオの質問を広げた 20 問前後。断る質問（範囲外、データなし、不正入力）を含む。各質問に、使う軸（月・時間帯・地域・店舗・商品）と指標（売上・在庫・顧客・予測）を付ける</td>
<td>カタログがある。MVP で答える質問に印が付いている</td>
<td><a href="requirements.md"><code>docs/requirements.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
</table>

## Phase 3 設計

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>Step</th>
<th width="38%">内容</th>
<th width="26%">完了条件</th>
<th width="16%">成果物</th>
<th nowrap align="center">完了</th>
</tr>
<tr>
<td nowrap>3-1</td>
<td nowrap>画面設計</td>
<td>画面一覧と画面遷移（シナリオの流れに沿う）。MVP の画面（ログイン、質問。質問の画面に、返答文・グラフ・表が出る）から決める</td>
<td>画面一覧と遷移図があり、MVP の画面が決まっている</td>
<td><a href="design.md"><code>docs/design.md</code></a> の画面設計</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-2</td>
<td nowrap>モック</td>
<td>画面ごとのモックデザイン（見た目の見本）。MVP の画面から作る</td>
<td>モックを見て OK</td>
<td><a href="mock/README.md"><code>docs/mock/</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-3</td>
<td nowrap>データ設計</td>
<td>使うデータの設計。使える公開データ（M5 など）は使い、使えない部分は合成する。出どころ、項目（時間帯・在庫・顧客・地域）、規模（店舗数・商品数・日数）、合成する部分に仕込む規則（季節性・曜日・時間帯の山・地域差・欠品・販促）を決める。利用規約（再配布・Public リポジトリ・個人情報）を確認し、結果を書く</td>
<td>質問カタログの全問に答えられる項目と規模が書けている。公開データを使うかどうかが、規約の確認つきで決まっている。予測の評価に使う規則が決まっている</td>
<td><a href="data-design.md"><code>docs/data-design.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-4</td>
<td nowrap>ER 図</td>
<td>ER 図（テーブル、項目、関係）。質問カタログの軸と指標が出せる項目にする。業務データのテーブル（店舗・商品・在庫・売上・顧客）と、分析用の集計（ビューなど）を分けて設計する</td>
<td>ER 図がある</td>
<td><a href="design.md"><code>docs/design.md</code></a> の ER 図</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-5</td>
<td nowrap>DB スキーマ</td>
<td>テーブルごとの列・型、主キー・外部キー、制約（NOT NULL など）、インデックス。認証用のユーザーのテーブルも含める。日次売上のような大きいテーブルは、件数の見込みも書く</td>
<td>全テーブルの列・型・キー・制約が書けている。ER 図と食い違わない</td>
<td><a href="design.md"><code>docs/design.md</code></a> の DB スキーマ</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-6</td>
<td nowrap>構成設計</td>
<td>アーキテクチャ設計（フロント・API（Go と Gin）・DB・LLM・公開先の関係）を図にする（draw.io か Mermaid）。フォルダ構成案</td>
<td>構成図とフォルダ構成案がある</td>
<td><a href="design.md"><code>docs/design.md</code></a> の構成設計</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-7</td>
<td nowrap>ADR</td>
<td>MVP に要る ADR だけ（構成（Go と Gin を含む）、DB、API 仕様の正、テスト方針、データの作り方、認証方式）を INDEX 付きで書く。テスト方針には、E2E と単体の分け方、TDD の対象と対象外（LLM の回答は evals）を書く</td>
<td>ADR が Accepted</td>
<td><a href="adr/INDEX.md"><code>docs/adr/</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-8</td>
<td nowrap>API 仕様</td>
<td>OpenAPI で、最初の 4 本（ログイン、集計、予測、チャット）を書く</td>
<td>OpenAPI がある</td>
<td><a href="../openapi.yaml"><code>openapi.yaml</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-9</td>
<td nowrap>テストリスト</td>
<td>機能一覧（2-5）と質問カタログ（2-7）の項目ごとに、テストケースを並べる（正常、異常、断る質問、境界）。テストの題名に、機能の No. を入れる（機能とテストを結ぶ）。種類（Hurl、go test、Playwright、evals）を付け、MVP の分に印を付ける。書いて終わりにせず、作業中に見つけたケースを足していく</td>
<td>全機能にテストが 1 つ以上ある。MVP の分に印が付いている</td>
<td><a href="test-list.md"><code>docs/test-list.md</code></a></td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>3-10</td>
<td nowrap>Issue</td>
<td>機能一覧の機能と、MVP に要る作業（データ・公開・監視）を、1 つ 1 Issue で起票する</td>
<td>Issue が並ぶ</td>
<td>Issues</td>
<td nowrap align="center">☐</td>
</tr>
</table>

## Phase 4 MVP 開発

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>Step</th>
<th width="38%">内容</th>
<th width="26%">完了条件</th>
<th width="16%">成果物</th>
<th nowrap align="center">完了</th>
</tr>
<tr>
<td nowrap>4-1</td>
<td nowrap>開発環境</td>
<td><code>.devcontainer/</code>（Go、PostgreSQL、Hurl、Playwright など）。接続情報と署名鍵は <code>.env</code> に置き、<code>.gitignore</code> に登録する</td>
<td>コンテナで開発でき、<code>.env</code> が git に入らない</td>
<td><code>.devcontainer/</code>、<code>.gitignore</code></td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-2</td>
<td nowrap>MVP の E2E テスト<br>(Red)</td>
<td>MVP の 1 本の流れだけ、E2E を書く（外側のループ）。Hurl で「ログイン → トークンで質問 1 つの集計」の 1 本、Playwright で「ログイン → 文章で質問 → 返答文とグラフが出て、表に切り替えられる」の 1 本（LLM は決まった応答に差し替える）。誤りは 401 などの残りは、4-5 以降で 1 件ずつ足す。AI が書き、人が読んで仕様として正しいかを見る。まだ実装はしない</td>
<td>2 本とも動いて、未実装のために失敗する（Red）。人が読んで OK</td>
<td>E2E テスト（Hurl、Playwright）</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-3</td>
<td nowrap>DB</td>
<td>ER 図とスキーマ（3-4、3-5）から PostgreSQL にテーブルを作る（接続情報は <code>.env</code>）</td>
<td>migration でテーブルができる</td>
<td>migration</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-4</td>
<td nowrap>データ</td>
<td>合成データの生成スクリプト（乱数固定で再現可能）、seed</td>
<td>件数・整合性のテストが通る。同じ乱数の種で、同じ合成データになる</td>
<td>スクリプト、seed</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-5</td>
<td nowrap>認証</td>
<td>ログインしてトークンを得る。4-2 の Hurl の 1 つ目（ログイン）を通す。誤りは 401 を E2E に 1 件足し（Red）、単体 Red → 実装 → つないで Green（教材の step01〜04）。署名鍵は <code>.env</code></td>
<td>正しい認証情報で 200 とトークン、誤りは 401</td>
<td>認証 API とテスト</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-6</td>
<td nowrap>集計 API</td>
<td>質問 1 つ（例: 月別の店舗売上）を集計 API で返し、4-2 の Hurl を最後まで通す。トークンなしは 401 を E2E に 1 件足し（Red）、実装して Green（教材の step05〜06 と同じ流れ）</td>
<td>トークン付きで質問 1 つの結果が返り、トークンなしは 401</td>
<td>集計 API 1 本とテスト</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-7</td>
<td nowrap>evals</td>
<td>MVP の質問（月別の店舗売上。言い換えを含む）と、断る質問（範囲外・データなし・不正入力）に、期待する API 呼び出し（または断り）を付ける。LLM の回答は TDD でなく evals で見る</td>
<td>評価データがあり、実行すると Red になる</td>
<td><code>evals/</code></td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-8</td>
<td nowrap>チャット</td>
<td>前に ADR（使うモデルの選定）。LLM（Claude API）が MVP の質問を集計 API 呼び出しに変換し、結果を返答文と根拠付きで返す。集計できない質問は断る</td>
<td>evals が通る（期待する API 呼び出しになる。回答の数値が結果と一致する）</td>
<td>チャット API</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-9</td>
<td nowrap>利用上限</td>
<td><b>LLM の利用上限（回数や費用）を設定する</b>。超えたときの応答も決める。公開（4-11）の前に入れる</td>
<td>上限を超えると、チャットが断る</td>
<td>利用上限の設定とテスト</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-10</td>
<td nowrap>最小の画面</td>
<td>ログインと質問の 2 つの画面をつなぐ。質問の画面には、入力欄・返答文・グラフと表の切り替え・根拠・断りを作る。4-2 の Playwright のテストが通るように、画面を作る</td>
<td>ログインして、文章の質問 1 つが、返答文・グラフ・表（切り替え）・根拠付きで画面に出る。Playwright のテストが通る</td>
<td>最小の画面とテスト</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-11</td>
<td nowrap>公開</td>
<td>前に ADR（公開先の構成）。MVP を公開する（環境変数を公開先にも登録）</td>
<td>公開 URL でログインして、質問が通る</td>
<td>公開 URL</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>4-12</td>
<td nowrap>監視</td>
<td>前に ADR（監視の構成）。サービス監視（Cloud Monitoring の稼働チェックとアラート）を設定する</td>
<td>監視画面で状態が見える</td>
<td>監視の設定</td>
<td nowrap align="center">☐</td>
</tr>
</table>

## Phase 5 機能拡張

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>Step</th>
<th width="38%">内容</th>
<th width="26%">完了条件</th>
<th width="16%">成果物</th>
<th nowrap align="center">完了</th>
</tr>
<tr>
<td nowrap>5-1</td>
<td nowrap>集計の拡張</td>
<td>質問カタログ全体へ。テストリスト（3-9）から 1 仕様ずつ、テストを書いて Red → 実装して Green → 必要なら Refactor。断る仕様（範囲外、データなし、不正入力）を先に書く。質問ごとに、evals にも足す。Issue を 1 つずつ閉じる</td>
<td>カタログの集計系が全部 Green</td>
<td>集計 API とテスト一式</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>5-2</td>
<td nowrap>評価指標</td>
<td>予測の評価の決め方（M5 に倣い、時系列で分割し、ベースラインと比べる）。指標の計算は既知の値で単体テスト</td>
<td>既知の値で、指標の単体テストが通る</td>
<td>指標の計算とテスト</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>5-3</td>
<td nowrap>予測モデル</td>
<td>前に ADR（手法と実装場所）。ベースライン（季節ナイーブなど）から 1〜2 手法へ</td>
<td>評価表（手法×指標、ベースライン比較）が出る</td>
<td>予測モデル、評価表</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>5-4</td>
<td nowrap>予測 API</td>
<td>予測を API で返す（3-8 の仕様どおり）。チャットの evals に予測の質問を足して通す</td>
<td>予測 API が通る。予測の質問の evals が通る</td>
<td>予測 API、<code>evals/</code></td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>5-5</td>
<td nowrap>グラフ</td>
<td>予測のグラフ（実績と予測を並べる）と、切り口ごとのグラフを足す。MVP の集計グラフは 4-10</td>
<td>質問カタログの主要な質問が、グラフと根拠付きで画面に出る</td>
<td>フロントの画面</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>5-6</td>
<td nowrap>チャット画面</td>
<td>チャットで続けて質問し、待ち・エラー・質問の例などを見られる画面（回答・グラフ・根拠の基本は 4-10）</td>
<td>質問カタログの主要な質問が、チャット画面で通る（Playwright で確かめる）</td>
<td>フロントの画面</td>
<td nowrap align="center">☐</td>
</tr>
</table>

## Phase 6 レビューと仕上げ

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>Step</th>
<th width="38%">内容</th>
<th width="26%">完了条件</th>
<th width="16%">成果物</th>
<th nowrap align="center">完了</th>
</tr>
<tr>
<td nowrap>6-1</td>
<td nowrap>レビュー</td>
<td>AI に「指摘だけ」を出させる（コードの読みやすさ、セキュリティ）。指摘を Issue に起票する</td>
<td>指摘が Issue になっている</td>
<td>Issues</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>6-2</td>
<td nowrap>改善</td>
<td>起票した Issue を 1 つ以上直して閉じる</td>
<td>指摘 → 起票 → 消化を 1 回以上</td>
<td>修正、閉じた Issue</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>6-3</td>
<td nowrap>セキュリティ・プライバシー点検</td>
<td>（任意）セキュリティとプライバシーの点検</td>
<td>点検の結果がある</td>
<td>Issues</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>6-4</td>
<td nowrap>README</td>
<td>1-3 の README を、5 項目（アプリは何か、公開 URL、使い方、技術と構成、AI との協働）に育てる。画面写真</td>
<td>README が 5 項目そろう</td>
<td>README</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>6-5</td>
<td nowrap>ADR の棚卸し</td>
<td>ADR の状態と INDEX を見直す</td>
<td>INDEX が今の状態と合っている</td>
<td><code>docs/adr/</code></td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>6-6</td>
<td nowrap>説明の確認</td>
<td>企画意図・要件・設計を、自分の言葉で説明できるか確認する。生成されたコードを説明・修正できるか確認する</td>
<td>説明できる</td>
<td>—</td>
<td nowrap align="center">☐</td>
</tr>
</table>

## 品質ゲート

<table>
<tr>
<th nowrap>No.</th>
<th nowrap>Phase</th>
<th width="480">受入条件（合格基準）</th>
<th nowrap>対応ステップ</th>
<th nowrap align="center">判定</th>
</tr>
<tr>
<td nowrap>1</td>
<td nowrap>Phase 1 企画</td>
<td>企画のドキュメントがある</td>
<td nowrap>1-2、1-4</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2</td>
<td nowrap>Phase 2 要件定義</td>
<td>要件定義のドキュメントがある</td>
<td nowrap>2-1〜2-7</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3</td>
<td nowrap>Phase 3 設計</td>
<td>設計のドキュメントがある</td>
<td nowrap>3-1〜3-8</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4</td>
<td nowrap rowspan="8">Phase 4 MVP 開発</td>
<td>フロントエンドの画面が動作する</td>
<td nowrap>4-10、5-5、5-6</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>5</td>
<td>データベースを設計し、実際に作って使っている</td>
<td nowrap>3-3、3-4、3-5、4-3、4-4</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>6</td>
<td>Go の REST API が動作し、DB と連携している</td>
<td nowrap>4-6、5-1</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>7</td>
<td>認証で API を保護している</td>
<td nowrap>4-5、4-6</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>8</td>
<td>デプロイして URL でアクセスできる</td>
<td nowrap>4-11</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>9</td>
<td>サービス監視を設定し、状態を確認できている</td>
<td nowrap>4-12</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>10</td>
<td>外部サービスを活用している（デプロイ・監視など）</td>
<td nowrap>4-11、4-12</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>11</td>
<td>任意: AI 機能（Claude API）</td>
<td nowrap>4-8</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>12</td>
<td nowrap rowspan="3">Phase 6 レビューと仕上げ</td>
<td>GitHub でバージョン管理し、Issue で管理している（指摘 → 起票 → 消化）</td>
<td nowrap>1-3、3-10、6-1、6-2</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>13</td>
<td>AI と協働して開発し、生成されたコードを自分で説明・修正できている（README に記載）</td>
<td nowrap>6-4、6-6</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>14</td>
<td>任意: セキュリティ・プライバシーの点検</td>
<td nowrap>6-3</td>
<td nowrap align="center">☐</td>
</tr>
</table>

## 参考資料

<table>
<tr>
<th nowrap>分類</th>
<th width="480">内容</th>
<th nowrap>リンク</th>
<th nowrap>対象ステップ</th>
</tr>
<tr>
<td nowrap>TDD</td>
<td>Go と Gin のログイン・TODO API を、テスト先行（Hurl と go test）と AI の実装で作る 6 ステップの手順書</td>
<td nowrap><a href="https://github.com/tmhashimoto/tdd-tutorial">tdd-tutorial（GitHub）</a></td>
<td nowrap>1-5</td>
</tr>
<tr>
<td nowrap>ADR</td>
<td>設計判断の記録（ADR）を実装前に書き、AI にも読ませて開発を進める「ADR 駆動」の解説記事</td>
<td nowrap><a href="https://zenn.dev/miyan/articles/adr-driven-dev-ai-context-precision-2026">Zenn の記事</a></td>
<td nowrap>1-5</td>
</tr>
<tr>
<td nowrap>Swagger</td>
<td>API 仕様（OpenAPI）を書く・見る・試すためのツール群の公式サイト</td>
<td nowrap><a href="https://swagger.io/">swagger.io</a></td>
<td nowrap>3-8</td>
</tr>
</table>
