# ロードマップ

店舗の売上・在庫・顧客のデータを会話で分析し、需要予測も答えるアプリ「StoreChat」を作る手順（企画は [plan.md](plan.md)）。

ADR 駆動と TDD で進める。ログインして、文章の質問 1 つに答える最小の流れ（MVP）を先に通し、そこへ機能を足す。課題の必須要素を満たすステップは、「品質ゲート」にある。

## 開発フロー

<table>
<tr>
<th nowrap>No.</th>
<th nowrap>Stage</th>
<th>ゴール</th>
</tr>
<tr>
<td nowrap>1</td>
<td nowrap><a href="#stage-1-企画">企画</a></td>
<td>何を作るか・誰のためかが決まり、進め方・リポジトリ・ドキュメントサイトが整っている</td>
</tr>
<tr>
<td nowrap>2</td>
<td nowrap><a href="#stage-2-要件定義">要件定義</a></td>
<td>何を・なぜ・どこまで作るかが PRD で決まり、細目が機能一覧・質問カタログ・非機能要件で決まっている</td>
</tr>
<tr>
<td nowrap>3</td>
<td nowrap><a href="#stage-3-設計">設計</a></td>
<td>どう作るかが ADR と Design Doc で決まり、細目が画面のモック・設計書・OpenAPI で決まっている</td>
</tr>
<tr>
<td nowrap>4</td>
<td nowrap><a href="#stage-4-mvp-開発">MVP 開発</a></td>
<td>ログインして、文章の質問 1 つに答えるアプリが、公開 URL で動き、監視されている。非機能要件の数字を、実測で確かめている</td>
</tr>
<tr>
<td nowrap>5</td>
<td nowrap><a href="#stage-5-機能拡張">機能拡張</a></td>
<td>質問カタログ全体・需要予測・予測のグラフ・チャット画面と、表の並べ替え・CSV 保存、会話の履歴、ロール別の見える範囲、ガイド、日次の集計と集計のページ・Excel の保存がそろう</td>
</tr>
<tr>
<td nowrap>6</td>
<td nowrap><a href="#stage-6-検証と仕上げ">検証と仕上げ</a></td>
<td>レビューとデザイン QA の指摘の消化と、README まで終わり、自分の言葉で説明できる</td>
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
<td>全部合成する（M5 は規約により使わない）。顧客は架空で、個人情報を含めない</td>
<td nowrap>3-1、3-2、4-4</td>
</tr>
<tr>
<td nowrap>予測</td>
<td>商品×店舗の日次売上を、28 日先まで。評価は M5 に倣い、時系列で分割し、ベースラインと比べる</td>
<td nowrap>5-2、5-3</td>
</tr>
<tr>
<td nowrap>認証</td>
<td>ログインしたユーザーだけが API を使える</td>
<td nowrap>3-2</td>
</tr>
<tr>
<td nowrap>公開</td>
<td>URL を公開し、監視する</td>
<td nowrap>4-11、4-12</td>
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
<td>Next.js、React、TypeScript、Tailwind CSS、shadcn/ui</td>
<td nowrap>3-2、3-3</td>
</tr>
<tr>
<td nowrap>バックエンド</td>
<td>Go、Gin</td>
<td nowrap>3-2</td>
</tr>
<tr>
<td nowrap>認証</td>
<td>Identity Platform（Google と、メール・パスワード）</td>
<td nowrap>3-2、4-5、6-5</td>
</tr>
<tr>
<td nowrap>DB</td>
<td>PostgreSQL</td>
<td nowrap>3-6、4-3</td>
</tr>
<tr>
<td nowrap>LLM</td>
<td>Claude API</td>
<td nowrap>4-8</td>
</tr>
<tr>
<td nowrap>予測</td>
<td>Python、LightGBM</td>
<td nowrap>5-2、5-3</td>
</tr>
<tr>
<td nowrap>API 仕様</td>
<td>OpenAPI</td>
<td nowrap>3-8</td>
</tr>
<tr>
<td nowrap>テスト</td>
<td>Hurl（API の E2E）、go test（単体）、Playwright（画面の E2E）、pytest（予測の単体）</td>
<td nowrap>4-2、5-2</td>
</tr>
<tr>
<td nowrap>LLM の評価</td>
<td>evals（自作）</td>
<td nowrap>4-7</td>
</tr>
<tr>
<td nowrap>開発環境</td>
<td>Docker、devcontainer</td>
<td nowrap>4-1</td>
</tr>
<tr>
<td nowrap>公開</td>
<td>Cloud Run（画面と API）、AlloyDB Express（DB）。イメージは Artifact Registry、秘密は Secret Manager</td>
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
</table>

## 開発方針（TDD・ADR）

進め方と AI との分担は [ADR-0001](adr/0001-development-approach.md)、テストの方針と TDD の対象は [ADR-0005](adr/0005-testing.md)、文書の役割と順は [ADR-0017](adr/0017-document-roles.md)、AI が守る規則は [CLAUDE.md](../CLAUDE.md)。

## Stage 1 企画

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
<td>全体をステージとステップに分け、ステップごとに内容・完了条件・成果物を決める。課題の必須要素がどのステップに入るかを確かめ、前提条件を決める</td>
<td>全ステップに完了条件がある。必須要素がすべてどこかのステップに入っている</td>
<td><a href="roadmap.md"><code>docs/roadmap.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-2</td>
<td nowrap>コンセプト</td>
<td>テーマ、アプリ名、ひとことの説明、解決したい困りごとを決める</td>
<td>「誰の、どんな困りごとを、何で解決するアプリか」を 1 文で言える</td>
<td><a href="plan.md"><code>docs/plan.md</code></a> の冒頭</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-3</td>
<td nowrap>リポジトリ</td>
<td>GitHub に公開リポジトリを作り、文書と、最小限の README・LICENSE を push する</td>
<td>リポジトリが公開され、文書・README・LICENSE が push されている</td>
<td>GitHub のリポジトリ、README、LICENSE</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-4</td>
<td nowrap>企画書</td>
<td>目的、利用者、提供価値、データの方針、予測の定義を書く</td>
<td>目的・利用者・提供価値・データ方針・予測の定義が書けている</td>
<td><a href="plan.md"><code>docs/plan.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-5</td>
<td nowrap>開発方針<br>(TDD・ADR・文書)</td>
<td>開発の進め方を ADR-0001 に、文書の役割を ADR-0017 に、AI が守る規則を <code>CLAUDE.md</code> に書く</td>
<td>ADR-0001 と ADR-0017 が Accepted。<code>CLAUDE.md</code> に TDD の規則がある</td>
<td><a href="adr/0001-development-approach.md">ADR-0001</a>、<a href="adr/0017-document-roles.md">ADR-0017</a>、<a href="../CLAUDE.md"><code>CLAUDE.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>1-6</td>
<td nowrap>ドキュメントサイト</td>
<td>ADR で道具を決めてから、<code>docs/</code> の文書を Web サイトにして、GitHub Pages で公開する。API 仕様（3-8）も、同じサイトで読めるようにする</td>
<td>公開 URL で、文書が読める。<code>main</code> へのプッシュで、サイトが更新される</td>
<td><a href="adr/0018-docs-site.md">ADR-0018</a>、ドキュメントサイトの URL</td>
<td nowrap align="center">☑</td>
</tr>
</table>

## Stage 2 要件定義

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
<td>利用者の今の仕事を聞く（見ているデータ、使う道具、困りごと）。聞ける相手がいなければ、公開情報で代える</td>
<td>ヒアリングの記録がある（相手と日付、または参照元）</td>
<td><a href="users.md#ヒアリング記録"><code>docs/users.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-2</td>
<td nowrap>ペルソナ</td>
<td>ヒアリングをもとに、利用者を 1〜2 人の具体的な人物にする</td>
<td>ペルソナごとに、役割・困りごと・見ているデータが書けている</td>
<td><a href="users.md#ペルソナ"><code>docs/users.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-3</td>
<td nowrap>ユーザーシナリオ</td>
<td>ペルソナが、いつ、何を知りたくて、どう操作し、何が分かるかを、2〜3 本書く</td>
<td>ペルソナごとにシナリオが 1 本以上ある</td>
<td><a href="users.md#ユーザーシナリオ"><code>docs/users.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-4</td>
<td nowrap>業務フロー</td>
<td>利用者の仕事の流れを、今と、アプリを使ったあとの 2 つの図にする。シナリオの各場面が、流れのどこに当たるかを示す</td>
<td>今の流れとアプリ後の流れの図がある。機能一覧に出す機能が、図から拾える</td>
<td><a href="users.md#業務フロー"><code>docs/users.md</code></a>、図</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-5</td>
<td nowrap>PRD</td>
<td>ペルソナ・シナリオ・業務フローを受けて、何を・なぜ・どこまで作るかを 1 枚にまとめる。細目は、2-6〜2-8 で決める</td>
<td>コアジョブが 1 文で書けている。Must だけで、MVP の流れが途切れない。やらないこと（Won't）が書けている</td>
<td><a href="prd.md"><code>docs/prd.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-6</td>
<td nowrap>機能一覧</td>
<td>シナリオと業務フローから、機能を 1 つずつ並べる。MVP の範囲（PRD の Must）に印を付け、MVP の機能には受入条件（具体例）を付ける</td>
<td>MVP の範囲が決まっている。MVP の機能に受入条件がある</td>
<td><a href="requirements.md"><code>docs/requirements.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-7</td>
<td nowrap>質問カタログ</td>
<td>シナリオの質問を、20 問前後に広げる。断る質問（範囲外、データなし、不正入力）も入れる。各質問に、切り口（月・時間帯・地域・店舗・商品）と指標（売上・在庫・顧客・予測）を付ける</td>
<td>カタログがある。MVP で答える質問に印が付いている</td>
<td><a href="requirements.md"><code>docs/requirements.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2-8</td>
<td nowrap>非機能要件</td>
<td>正確さ、応答時間、LLM の費用上限、稼働率、同時に使う人数の見込み、認証、公開範囲、データの扱い、使いやすさを決める。数字には、仮か確定か・根拠・測定方法・見直しの時期を付ける（応答時間は P95）</td>
<td>非機能要件が書けている。数字のある要件すべてに、根拠・測定方法・見直しの時期がある</td>
<td><a href="requirements.md"><code>docs/requirements.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
</table>

## Stage 3 設計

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
<td nowrap>データ設計</td>
<td>使える公開データは使い、使えない部分は合成する。出どころ・項目・規模と、合成する部分に仕込む規則（季節性・欠品・販促など）を決める。利用規約を確認し、結果を書く</td>
<td>質問カタログの全問に答えられる項目と規模、予測の評価に使う規則が決まっている。公開データを使うかどうかが、規約の確認つきで決まっている</td>
<td><a href="data-design.md"><code>docs/data-design.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-2</td>
<td nowrap>ADR</td>
<td>MVP に要る決定を、ADR に書く（構成、DB、API 仕様の正、テスト方針、データの作り方、認証方式）。一覧（INDEX）も作る</td>
<td>ADR が Accepted</td>
<td><a href="adr/README.md"><code>docs/adr/</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-3</td>
<td nowrap>Design Doc</td>
<td>PRD と ADR を受けて、どう作るかを 1 枚にまとめる（構成の図、主な流れと失敗したときの動き、選んだ案と捨てた案、リスク）。ディレクトリ構成も決め、非機能要件の数字を、実現できるか突き合わせる</td>
<td>構成図とディレクトリ構成案がある。主な流れに、失敗したときの動きがある。非機能要件の数字ごとに、達成の手段がある</td>
<td><a href="design-doc.md"><code>docs/design-doc.md</code></a>、<a href="design.md"><code>docs/design.md</code></a> のディレクトリ構成</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-4</td>
<td nowrap>画面設計</td>
<td>画面一覧と画面遷移を、シナリオの流れに沿って決める。MVP の画面（ログイン、質問）から決める。見た目の決まり（配色・字体・形・フォーカス）も決める</td>
<td>画面一覧と遷移図があり、MVP の画面が決まっている。見た目の決まりがある</td>
<td><a href="design.md"><code>docs/design.md</code></a> の画面設計</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-5</td>
<td nowrap>モック</td>
<td>画面ごとに、見た目の見本を作る。MVP の画面から作る</td>
<td>モックを見て OK</td>
<td><a href="mock/README.md"><code>docs/mock/</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-6</td>
<td nowrap>ER 図</td>
<td>テーブル、項目、関係を図にする。質問カタログの切り口と指標が出せる項目にし、業務データのテーブルと、分析用の集計（ビュー）を分ける</td>
<td>ER 図がある</td>
<td><a href="design.md"><code>docs/design.md</code></a> の ER 図</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-7</td>
<td nowrap>DB スキーマ</td>
<td>テーブルごとに、列・型、キー、制約、インデックスを決める。認証用のユーザーのテーブルも含める。大きいテーブルは、行数の見込みも書く</td>
<td>全テーブルの列・型・キー・制約が書けている。ER 図と食い違わない</td>
<td><a href="design.md"><code>docs/design.md</code></a> の DB スキーマ</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-8</td>
<td nowrap>API 仕様</td>
<td>OpenAPI で、最初の 4 本（ログイン、集計、予測、チャット）を書く。全部の操作に例を付ける</td>
<td>OpenAPI がある。ドキュメントサイトで読める</td>
<td><a href="../openapi.yaml"><code>openapi.yaml</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-9</td>
<td nowrap>テストリスト</td>
<td>機能一覧と質問カタログの項目ごとに、テストケース（正常、異常、断る質問、境界）を並べる。題名に機能の No. を入れ、種類（Hurl、go test、Playwright、evals）と MVP の印を付ける</td>
<td>全機能にテストが 1 つ以上ある。MVP の分に印が付いている</td>
<td><a href="test-list.md"><code>docs/test-list.md</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3-10</td>
<td nowrap>Issue</td>
<td>機能一覧の機能と、MVP に要る作業（開発環境・E2E・DB・データ・evals・公開・監視）を、1 つ 1 Issue で起票する</td>
<td>機能一覧の全機能と、MVP に要る作業に、Issue がある</td>
<td><a href="https://github.com/Starlight-Tree/StoreChat/issues">Issues</a></td>
<td nowrap align="center">☑</td>
</tr>
</table>

## Stage 4 MVP 開発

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
<td>開発コンテナ（Go、PostgreSQL、Hurl、Playwright）を作る。接続情報と署名鍵は <code>.env</code> に置き、git に入れない</td>
<td>コンテナで開発でき、<code>.env</code> が git に入らない</td>
<td><a href="../.devcontainer/"><code>.devcontainer/</code></a>、<a href="../.gitignore"><code>.gitignore</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-2</td>
<td nowrap>MVP の E2E テスト<br>(Red)</td>
<td>MVP の流れを通す E2E を、2 本だけ書く。実装はまだしない。<br>・Hurl: ログイン → トークンで質問 1 つを集計<br>・Playwright: ログイン → 文章で質問 → 返答文とグラフが出て、表に切り替えられる（LLM は決まった応答に差し替える）</td>
<td>2 本とも動いて、未実装のために失敗する（Red）。人が読んで OK</td>
<td>E2E テスト（<a href="../backend/e2e/mvp.hurl">Hurl</a>、<a href="../frontend/e2e/mvp.spec.ts">Playwright</a>）</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-3</td>
<td nowrap>DB</td>
<td>DB スキーマ（3-7）のとおりに、PostgreSQL にテーブルを作る</td>
<td>migration でテーブルができる</td>
<td><a href="../backend/migrations/">migration</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-4</td>
<td nowrap>データ</td>
<td>合成データを作るスクリプトと、DB に入れる seed を作る</td>
<td>件数・整合性のテストが通る。同じ乱数の種で、同じ合成データになる</td>
<td><a href="../backend/internal/seed/">スクリプト</a>、<a href="../backend/cmd/seed/">seed</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-5</td>
<td nowrap>認証</td>
<td>ログインしてトークンを得る API を作り、4-2 の Hurl のログインの部分を通す。「誤った認証情報は 401」のテストを足す</td>
<td>正しい認証情報で 200 とトークン、誤りは 401</td>
<td><a href="../backend/internal/auth/">認証 API とテスト</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-6</td>
<td nowrap>集計 API</td>
<td>質問 1 つ（例: 月別の店舗売上）を返す集計 API を作り、4-2 の Hurl を最後まで通す。「トークンなしは 401」のテストを足す</td>
<td>トークン付きで質問 1 つの結果が返り、トークンなしは 401</td>
<td><a href="../backend/internal/analytics/">集計 API 1 本とテスト</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-7</td>
<td nowrap>evals</td>
<td>MVP の質問（言い換えを含む）と、断る質問（範囲外、データなし、不正入力）に、期待する API 呼び出し（または断り）を付けた評価データを作る</td>
<td>評価データがあり、実行すると Red になる</td>
<td><a href="../evals/"><code>evals/</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-8</td>
<td nowrap>チャット</td>
<td>ADR で使うモデルを決めてから作る。Claude API が、質問を集計 API の呼び出しに変え、結果を返答文と根拠つきで返す。集計できない質問は断る</td>
<td>evals が通る（期待する API 呼び出しになる。回答の数値が結果と一致する）</td>
<td><a href="adr/0008-chat-model.md">ADR-0008</a>、<a href="../backend/internal/chat/">チャット API</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-9</td>
<td nowrap>利用上限</td>
<td>LLM の利用上限（回数・費用）と、超えたときの応答を決めて入れる。公開（4-11）の前に済ませる</td>
<td>上限を超えると、チャットが断る</td>
<td><a href="adr/0009-usage-limits.md">ADR-0009</a>、<a href="../backend/internal/usage/">利用上限の設定とテスト</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-10</td>
<td nowrap>最小の画面</td>
<td>ログインと質問の 2 画面を作る。質問の画面には、入力欄、返答文、グラフと表の切り替え、根拠、断りを出す</td>
<td>ログインして、文章の質問 1 つの答えが画面に出る。4-2 の Playwright が通る。axe の自動検査で、違反がない</td>
<td><a href="../frontend/">最小の画面とテスト</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-11</td>
<td nowrap>公開</td>
<td>ADR で公開先の構成を決めてから、MVP を公開する。環境変数は、公開先にも登録する</td>
<td>公開 URL でログインして、質問が通る</td>
<td><a href="adr/0010-publishing.md">ADR-0010</a>、<a href="https://storechat-web-s33nbbb4da-an.a.run.app">公開 URL</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-12</td>
<td nowrap>監視</td>
<td>ADR で監視の構成を決めてから、Cloud Monitoring の稼働チェックとアラートを設定する</td>
<td>監視画面で状態が見える</td>
<td><a href="adr/0011-monitoring.md">ADR-0011</a>、<a href="../ops/terraform/monitoring.tf">監視の設定</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4-13</td>
<td nowrap>非機能要件の実測</td>
<td>公開した環境で、非機能要件の数字を測る（正答率・応答時間・費用・稼働率など）。測った値で、仮の数字を確定にするか、理由を残して見直す</td>
<td>数字のある非機能要件すべてに実測の値があり、「仮」が残っていない</td>
<td>実測の記録（<a href="nfr-measurement.md"><code>docs/nfr-measurement.md</code></a>）</td>
<td nowrap align="center">☑</td>
</tr>
</table>

## Stage 5 機能拡張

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
<td>集計を、質問カタログ全体に広げる。テストリストから 1 件ずつ進め、断る仕様（範囲外、データなし、不正入力）を先に作る。質問ごとに、evals にも足す</td>
<td>質問カタログの集計の質問が、全部 Green</td>
<td><a href="../backend/internal/analytics/">集計 API とテスト一式</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-2</td>
<td nowrap>評価指標</td>
<td>予測の評価の方法を決める（M5 に倣い、時系列で分割し、ベースラインと比べる）。指標の計算を作る</td>
<td>既知の値で、指標の単体テストが通る</td>
<td><a href="../forecaster/metrics.py">指標の計算</a>と<a href="../forecaster/test_metrics.py">テスト</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-3</td>
<td nowrap>予測モデル</td>
<td>ADR で手法と実装場所を決めてから、ベースライン（季節ナイーブなど）と、1〜2 の手法を作る</td>
<td>評価表（手法×指標、ベースライン比較）が出る</td>
<td><a href="adr/0012-forecasting.md">ADR-0012</a>、<a href="../forecaster/">予測モデル</a>、<a href="nfr-measurement.md#予測の評価">評価表</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-4</td>
<td nowrap>予測 API</td>
<td>予測を API で返す（仕様は 3-8）。evals に予測の質問を足して通す</td>
<td>予測 API が通る。予測の質問の evals が通る</td>
<td><a href="../backend/internal/forecast/">予測 API</a>、<a href="../evals/"><code>evals/</code></a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-5</td>
<td nowrap>ロール別の見える範囲</td>
<td>ADR でロールと店舗の持たせ方を決めてから、店長には担当の店舗だけ、本部には全店舗を返す</td>
<td>店長には担当の店舗だけ、本部には全店舗が返る（Hurl で確かめる）</td>
<td><a href="adr/0014-roles.md">ADR-0014</a>、<a href="../backend/internal/analytics/">集計 API</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-6</td>
<td nowrap>グラフ</td>
<td>予測のグラフ（実績と予測を並べる）と、切り口ごとのグラフを足す</td>
<td>質問カタログの主要な質問が、グラフと根拠付きで画面に出る</td>
<td><a href="../frontend/components/">フロントの画面</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-7</td>
<td nowrap>表の並べ替え・CSV 保存</td>
<td>結果の表を、列で並べ替えられるようにし、CSV で保存できるようにする</td>
<td>表を並べ替えられ、CSV で保存できる（Playwright で確かめる）</td>
<td><a href="../frontend/components/">フロントの画面</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-8</td>
<td nowrap>チャット画面</td>
<td>続けて質問できるようにし、待ち、エラー、質問の例の表示を足す。テーマ（ライト・ダーク）を切り替えられるようにする</td>
<td>質問カタログの主要な質問が、チャット画面で通る。テーマを切り替えられる（Playwright で確かめる）</td>
<td><a href="adr/0013-conversation.md">ADR-0013</a>、<a href="../frontend/">フロントの画面</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-9</td>
<td nowrap>会話の履歴</td>
<td>ADR で会話の残し方を決めてから、過去の会話を見返す欄と、新しい会話を始めるボタンを足す</td>
<td>過去の会話を見返せ、新しい会話を始められる（Playwright で確かめる）</td>
<td><a href="adr/0015-conversation-history.md">ADR-0015</a>、<a href="../backend/internal/chat/http/history.go">API</a>、<a href="../frontend/components/">フロントの画面</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-10</td>
<td nowrap>ガイドの API</td>
<td>ADR でガイドの作りを決めてから、選択肢の API（<code>GET /catalog</code>）とガイドの API（<code>POST /guide</code>）を作る</td>
<td>選んだ条件の結果が、AI なしで、質問と同じ集計と一致して返る。店長には担当の店舗だけが返る（Hurl と go test で確かめる）</td>
<td><a href="adr/0019-guide-mode.md">ADR-0019</a>、<code>openapi.yaml</code>、ガイドの API</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-11</td>
<td nowrap>ガイドの画面<br>(次の質問の候補)</td>
<td>設計書を先に直してから、空の画面に「ガイドモード」を足し、選んで進む流れを作る。ADR で出し方を決めてから、答えの下に、次の質問の候補を出す</td>
<td>質問カタログの集計・予測と同じ結果が、選ぶだけで画面に出て、会話の履歴にも残る。候補を押すと、AI を呼ばずに答えが出る（Playwright で確かめる）</td>
<td><a href="adr/0020-next-suggestions.md">ADR-0020</a>、設計書、フロントの画面</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-12</td>
<td nowrap>明細を写す</td>
<td>ADR で集計の基盤を決めてから、DB の明細を月ごとに BigQuery に写すバッチを作る。テーブル × 月を並行に流す</td>
<td>全部のテーブル・全部の月が載り、行数が DB と一致する。並行の数 1・2・4・8 の所要時間の表が出る</td>
<td><a href="adr/0042-warehouse-batch.md">ADR-0042</a>、<a href="../ops/terraform/warehouse.tf">置き場の定義</a>、写すバッチ</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-13</td>
<td nowrap>集計して戻す</td>
<td>BigQuery の SQL で月ごとに集計し、結果を DB の集計テーブルに戻す</td>
<td>DB で直接集計した値と、集計テーブルの値が一致する</td>
<td>集計の SQL、DB の集計テーブル</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-14</td>
<td nowrap>集計のページと Excel</td>
<td>集計のページを足し、Excel で保存できるようにする</td>
<td>集計のページが出て、Excel で保存できる。店長には担当の店舗だけが出る（Playwright で確かめる）</td>
<td>集計の API、フロントの画面</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-15</td>
<td nowrap>日次の実行</td>
<td>バッチを、1 日 1 回、自動で動かす</td>
<td>次の日に、自動で動いた記録がある</td>
<td>Cloud Run のジョブ、Cloud Scheduler</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-16</td>
<td nowrap>ファイルを出す</td>
<td>ADR でデータの出どころを決めてから、レジ・在庫・会員のシステムの代わりに、明細のファイル（CSV）と送り状を出すプログラムを作る</td>
<td>手元のフォルダに、全部の表・全部の月のファイルと送り状ができる。送り状の件数と合計が、生成したデータと一致する</td>
<td><a href="adr/0046-source-systems.md">ADR-0046</a>、<a href="../backend/cmd/sources/">ファイルを出すプログラム</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-17</td>
<td nowrap>載せて確かめる</td>
<td>置き場（Cloud Storage）のファイルを、システムごとのデータセットに載せ、送り状と件数・合計で確かめる。集計は、システムごとの明細を読む</td>
<td>本番で、全部の表・全部の月が載り、件数と合計が送り状と一致する。集計の表が、前と同じ値になる（その日のバッチの突き合わせが通る）</td>
<td><a href="../ops/terraform/warehouse.tf">置き場の定義</a>、載せるバッチ、確認</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-18</td>
<td nowrap>アプリの DB に配る</td>
<td>集計の表・日次のデータ・一覧を、BigQuery からアプリの DB に配り、件数と合計で確かめる。seed は、日次のデータを入れなくなる。手元は、フォルダのファイルから入れる</td>
<td>アプリの DB の日次のデータと集計テーブルが、配られた値だけでできている。E2E と、画面・チャットの数字が、前と同じ</td>
<td>配るバッチ、確認、seed</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-19</td>
<td nowrap>日次の切り替え</td>
<td>毎日のバッチを、載せる → 集計する → 配る → 確かめる の順にする。アプリの DB から BigQuery に写す道を無くす</td>
<td>本番で <code>run</code> が通り、画面の数字が、切り替えの前と同じ。定期実行の経路で動いた記録がある</td>
<td>Cloud Run のジョブ、README</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-20</td>
<td nowrap>レジを API で受け取る</td>
<td>模擬のレジに、CSV の作成を依頼する API を足す。バッチは、依頼して、出来たファイルを受け取り、置き場に置く。失敗は、間を広げてやり直す</td>
<td>本番で、レジのファイルが、API で受け取った物に替わる。<code>run</code> が通り、画面の数字が、前と同じ。定期実行の経路で動いた記録がある</td>
<td>模擬のレジ（Cloud Run のサービス）、受け取るバッチ</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-21</td>
<td nowrap>元の DB の変更を写す</td>
<td>ADR で出どころを DB に変えてから、レジ・在庫・会員の明細を元の DB に入れ、その変更を BigQuery に写す。バッチは、写しを再開し、追いついたら止めて、集計して配る</td>
<td>本番で <code>run</code> が通り、ストリームが止まっている。画面の数字が、切り替えの前と同じ。定期実行の経路で動いた記録がある</td>
<td><a href="adr/0047-source-databases-cdc.md">ADR-0047</a>、<a href="../ops/terraform/source_copy.tf">写しの定義</a>、写すバッチ</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-22</td>
<td nowrap>表示名</td>
<td>左下のアカウントに、メールアドレスでなく表示名を出す。最初はメールの @ より前にし、Google で入った人が、アカウントのメニューから変えられるようにする（テストアカウントは固定）</td>
<td>本番で、左下に表示名が出る。変えた名前が、開き直しても、ログインし直しても残る。マイグレーションと seed が本番で通っている</td>
<td><a href="adr/0049-display-name.md">ADR-0049</a>、マイグレーション 014、<code>PUT /me/display-name</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-23</td>
<td nowrap>役割ごとのページ</td>
<td>使える API とページを、役割で分ける。API 仕様に役割を書き、API が 1 か所で確かめる。本部だけが開ける「利用状況」（質問の数・AI の費用と上限）を足す</td>
<td>本番で、本部のメニューに「利用状況」が出て、数字が見える。店長には出ず、API は 403 を返す</td>
<td><a href="adr/0051-role-pages.md">ADR-0051</a>、<code>GET /usage/daily</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-24</td>
<td nowrap>欠品の見込み</td>
<td>在庫のレポートに、次の入庫までに在庫が切れそうな商品のタブを足す。入庫の予定は、在庫のシステムのマスタとして合成データに足し、ほかのマスタと同じ道で配る</td>
<td>本番で、「在庫」に「欠品の見込み」のタブが出て、件数と表が見える。日次の集計が、入庫の予定を配って確かめている</td>
<td><a href="adr/0052-stock-outlook.md">ADR-0052</a>、マイグレーション 015、<code>GET /inventory/outlook</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-25</td>
<td nowrap>発注点</td>
<td>在庫のレポートに、今の在庫が発注点（次の入庫までの予測需要＋安全在庫）以下の商品のタブを足す。表は足さず、アプリの DB を読むときに計算する</td>
<td>本番で、「在庫」に「発注点」のタブが出て、件数と表と、行ごとの在庫の推移のグラフが見える。行に、状態（欠品中・入庫までに切れる・入庫までもつ）が出る</td>
<td><a href="adr/0053-reorder-point.md">ADR-0053</a>、<code>GET /inventory/reorder-points</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-26</td>
<td nowrap>合成データの現実味</td>
<td>売上の合成データに、旬のずれ（月の水準が年ごとにずれる）と、店の日ごとの揺れを入れる（ADR-0058 の ①）。大きさは実データの傾向に合わせる</td>
<td>手元と本番のデータを作り直し、年ごとのずれと店の共通の揺れが、合わせる値の ±20% に入る。予測の評価を取り直し、評価の結果に新しい数字が出ている</td>
<td><a href="adr/0058-realistic-seed.md">ADR-0058</a>、<code>backend/internal/seed</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-27</td>
<td nowrap>A3 のレポート</td>
<td>ガイドの最後と、チャットの答えから、結果を A3 横 1 枚のレポートにまとめる。数字の欄は API が集計から作り、対策の欄は人が書く。画面で見て、PDF で保存する</td>
<td>本番で、ガイドの最後の「A3 レポートにする」と、答えの右下のアイコンから紙が出て、PDF を保存できる。紙の数字が、同じ条件の集計と一致する</td>
<td><a href="adr/0059-a3-report.md">ADR-0059</a>、<code>POST /reports/a3</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-28</td>
<td nowrap>気温</td>
<td>地域×日の気温の表（気象庁の値）を足し、飲料の売上を暑さに反応させる（ADR-0058 の ②）。気象のシステムの表として写し、予測の比較を取り直す（③）</td>
<td>本番の BigQuery（<code>storechat_raw_weather</code>）とアプリの DB に、4 地域 × 1,096 日の気温があり、日次の集計が確かめている。ADR-0057・0055 に、新しいデータでの数字が載っている</td>
<td><a href="adr/0062-weather.md">ADR-0062</a>、マイグレーション 017、<code>backend/internal/seed</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-29</td>
<td nowrap>要対応</td>
<td>ログイン後の最初の画面に、欠品中・入庫までに切れる・発注点以下の件数と、失う売上の多い 3 件を出す。押すと在庫の発注点のタブが開く</td>
<td>本番で、最初の画面に件数と 3 件が出て、押すと発注点のタブが開く。店長には担当の店舗だけが出る</td>
<td><a href="adr/0063-action-alerts.md">ADR-0063</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-30</td>
<td nowrap>在庫の推移のページ</td>
<td>店舗×商品ごとに、在庫の推移を大きなグラフで見るページを足す。発注点の線・次の入庫・予測で引いた在庫を重ねる。行の小さなグラフにも発注点の線を足す</td>
<td>本番で、要対応と発注点・欠品の見込みの行から商品のページが開き、発注点の線が見える</td>
<td><a href="adr/0065-stock-trend.md">ADR-0065</a>、<code>GET /inventory/stock-trend</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-32</td>
<td nowrap>発注点の確かさ</td>
<td>発注点を LightGBM の 95% 点から出す形を測り、採るかを ADR で決める。今の式は 95% に届かない</td>
<td>6 起点のカバー率と分位点の損失が ADR に載る。採るなら、本番の発注点が替わっている</td>
<td><a href="adr/0064-reorder-quantile.md">ADR-0064</a>、<code>evals/forecast/coverage.py</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-33</td>
<td nowrap>発注から入荷まで</td>
<td>合成データに発注（発注日・入荷日）を足し、商品ごとの入荷までの日数を持つ。発注点の日数に使う</td>
<td>手元と本番のデータを作り直し、発注点が入荷までの日数で計算されている</td>
<td><a href="adr/0066-order-lead-time.md">ADR-0066</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-31</td>
<td nowrap>欠品のリスク</td>
<td>発注点の一覧の各組に、次に発注できる入庫までに欠品する確率を、段階（高・中・低）とおそれが出る日つきで出す</td>
<td>本番で、発注点の表と在庫の推移のページに、段階と日が出る</td>
<td><a href="adr/0067-stockout-risk.md">ADR-0067</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-35</td>
<td nowrap>ホームのまとめ</td>
<td>最初の画面に、質問の入口・まとめ（変わったことを、決まった型の文で）・追う指標のカード（利用者が選ぶ。欠品のリスクの段階ごとの件数のカードを含む）・要対応を出す。各行と各カードから、その条件の質問に進める</td>
<td>本番で、ホームにまとめと指標のカードが出て、カードを足し外しでき、「なぜ？」から質問が始まる</td>
<td><a href="adr/0068-home-briefing.md">ADR-0068</a>、<a href="adr/0070-home-grid.md">ADR-0070</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-38</td>
<td nowrap>商品を名指しした売上</td>
<td>「牛乳の売上は？」に、商品で絞った売上を答える。カテゴリが混ざって決められないときだけ聞き返し、候補から選ばせる</td>
<td>本番で、牛乳とヨーグルトの売上がすぐ出て、バターは候補を押すと答えが出る</td>
<td><a href="adr/0071-product-sales.md">ADR-0071</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-36</td>
<td nowrap>答えられない質問を BigQuery で</td>
<td>用意した集計で答えられない質問だけ、AI が BigQuery の集計に読み取りの SQL を書いて答える。「確かめていない答え」の印と、使った SQL を出す。その答えを本部が確認し、採用したものは確かめ済みの SQL に足す（自動では足さない）。先に、本番の質問のログで、断った質問の割合を測る</td>
<td>本番で、断っていた質問の一部に印つきの答えが返り、その正答率が評価で測られている。本部が採用した質問は、次から確かめ済みの SQL で答える</td>
<td><a href="adr/0072-bigquery-fallback.md">ADR-0072</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-37</td>
<td nowrap>その人の設定を覚える</td>
<td>聞き返しへの答え（期間・切り口・商品）と好み（比べ方・追う指標）を、その人の分だけ覚え、次の答えに使う。答えに「覚えている設定」を出し、本人が一覧で見て消せる。定義と、見られるデータの範囲は変えない</td>
<td>本番で、聞き返しに答えた人が同じ質問をすると、聞き返さずに覚えた設定で答え、一覧から消すと、また聞き返す</td>
<td><a href="adr/0077-remembered-answers.md">ADR-0077</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-34</td>
<td nowrap>行事の発注期限</td>
<td>行事（クリスマスなど）の需要の予測と入荷までの日数から、間に合う発注の期限を出す</td>
<td>本番で、行事の前に、期限の近い商品が要対応に出る</td>
<td><a href="adr/0079-event-order-deadline.md">ADR-0079</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-39</td>
<td nowrap>「なぜ？」に答える</td>
<td>売上の前の年（か前の月）との差を、客数と客単価・店舗・カテゴリ・暦に分けて答える。最初の画面の「なぜ？」から聞ける</td>
<td>本番で、最初の画面の「なぜ？」を押すと、売上が動いた理由が、集計と一致する数字で出る</td>
<td><a href="adr/0080-why-sales-changed.md">ADR-0080</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-40</td>
<td nowrap>切れるおそれを聞く</td>
<td>切れるおそれが高い商品について、どの商品か・なぜか・どの店舗か・いつまでに発注すればよいかを、チャットで答える。最初の画面の、その行の下のボタンから聞ける</td>
<td>本番で、最初の画面のボタンを押すと、画面と同じ件数の答えが出る</td>
<td><a href="adr/0081-ask-about-stockout-risk.md">ADR-0081</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-42</td>
<td nowrap>在庫の言葉</td>
<td>「切れるおそれ」を「欠品リスク」、「失う売上」を「機会ロス」に替える。数え方と計算は変えない</td>
<td>本番の画面と答えに、新しい言葉だけが出る</td>
<td><a href="adr/0083-stockout-wording.md">ADR-0083</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-41</td>
<td nowrap>先に手を打つ 3 件</td>
<td>最初の画面の在庫の行に、欠品リスクが高い商品のうち、機会ロスの大きい 3 件を名指しで出す。要対応は、欠品中の商品だけにする</td>
<td>本番の最初の画面で、3 行と、欠品中だけの要対応が出る</td>
<td><a href="adr/0082-home-priority-items.md">ADR-0082</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-43</td>
<td nowrap>確かめ済みの質問</td>
<td>画面のボタンの質問を API に登録し、AI を通さずに、いつも同じ集計で答える。店舗 1 つに絞った集計と、結論から言う答えの文を足す</td>
<td>本番で、最初の画面とレポートのボタンを全部押し、質問と答えの、種類・対象・結論が合う</td>
<td><a href="adr/0084-verified-questions.md">ADR-0084</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-44</td>
<td nowrap>会話のページ</td>
<td>最初の画面で質問を送ると、会話のページ（<code>/c/会話の番号</code>）に移る。「戻る」と「← ホーム」で最初の画面に戻れる。広い画面では、答えの幅を広げる</td>
<td>本番の最初の画面で質問のボタンを押すと、会話のページに移り、「戻る」で最初の画面に戻る</td>
<td><a href="adr/0086-conversation-page.md">ADR-0086</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-45</td>
<td nowrap>進行中の月の比べ方</td>
<td>データが月の途中までの月は、前年の同じ日までと比べる。比べた期間を、最初の画面・レポート・Excel に書く</td>
<td>手元のデータを月の途中で切り、最初の画面とレポートの前年比が、チャットの答えと同じ数で出る</td>
<td><a href="adr/0088-month-to-date.md">ADR-0088</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-46</td>
<td nowrap>予測の自動化</td>
<td>夜のバッチが成功したら、続けて予測のジョブを Cloud Run で動かす。在庫が予測より新しい間は、予測を作った日の時点で出し、日付を添える</td>
<td>本番で夜の流れが 1 回動き、バッチのあとに、予測のジョブが成功で終わる</td>
<td><a href="adr/0089-forecast-after-batch.md">ADR-0089</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-47</td>
<td nowrap>毎日の架空データ</td>
<td>本番の元の DB に、前の日の分の架空のデータを、毎日 0:00 に足す。2026-11-30 までの数字は変えない</td>
<td>本番で 1 晩流し、最初の画面の時点・まとめ・先に手を打つ 3 件が、前の日のものになる</td>
<td><a href="adr/0090-daily-synthetic-data.md">ADR-0090</a></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-48</td>
<td nowrap>過去の発注点</td>
<td>在庫の推移のグラフに、発注点と安全在庫の平均の線・入荷・販売を描く。その日に作った予測から出し、予測は 35 日分残す</td>
<td>本番で、商品のページに直近 28 日の発注点の線・入荷・販売が出て、発注が足りていた回と足りなかった回が読める</td>
<td><a href="adr/0091-past-order-points.md">ADR-0091</a>、<code>GET /inventory/stock-trend</code></td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>5-49</td>
<td nowrap>店舗の見比べ</td>
<td>在庫の推移のページに、店舗を選ぶ欄と「店舗別」の表を足し、同じ商品の在庫を、全店舗で見比べられるようにする</td>
<td>本番で、商品のページから店舗を切り替えられ、表に全店舗が機会ロスの大きい順に並ぶ</td>
<td><a href="adr/0092-stock-trend-stores.md">ADR-0092</a>、<code>GET /inventory/store-trends</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5-50</td>
<td nowrap>会話のパネル</td>
<td>広い画面では、最初の画面で質問を送るか、ガイドを開くと、右のパネルに答えを出す。最初の画面の数字は、左に残す。「広げる」で会話のページに移れる</td>
<td>本番の最初の画面で質問のボタンを押すと、数字を残したまま、右に答えが出る。「広げる」と「戻る」で、同じ会話を行き来できる</td>
<td><a href="adr/0094-conversation-panel.md">ADR-0094</a></td>
<td nowrap align="center">☑</td>
</tr>
</table>

## Stage 6 検証と仕上げ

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
<td nowrap>コードレビュー</td>
<td>AI に、指摘だけを出させる（コードの読みやすさ、セキュリティ）。指摘を Issue に起票する</td>
<td>指摘が Issue になっている</td>
<td>Issues</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-2</td>
<td nowrap>セキュリティレビュー</td>
<td>（任意）攻撃されて困る所を確かめる（認証、権限、入力、秘密、利用上限）。指摘を Issue に起票する</td>
<td>レビューの結果がある</td>
<td>Issues</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-3</td>
<td nowrap>プライバシーレビュー</td>
<td>（任意）利用者のデータの扱いを確かめる（何を残すか、誰に見えるか、どこへ送るか、いつ消すか）。指摘を Issue に起票する</td>
<td>レビューの結果がある</td>
<td>Issues</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-4</td>
<td nowrap>改善</td>
<td>起票した Issue を、1 つ以上直して閉じる</td>
<td>レビューの指摘から起票した Issue が、1 つ以上閉じている</td>
<td>修正、閉じた Issue</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-5</td>
<td nowrap>Google ログイン</td>
<td>ログインを Identity Platform（Google と、テスト用のメール・パスワード）にする。Google は、だれでも入れるようにし、プライバシーポリシーのページを足す（<a href="adr/0029-identity-platform-login.md">ADR-0029</a>、<a href="adr/0030-open-google-login.md">ADR-0030</a>）</td>
<td>テストアカウントと、初めての Google アカウントでログインできる。登録のないメール・パスワードは断られる。E2E が Auth エミュレーターで通る</td>
<td><a href="adr/0029-identity-platform-login.md">ADR-0029</a>、<a href="adr/0030-open-google-login.md">ADR-0030</a>、認証のコードとテスト、ログイン画面、プライバシーポリシーのページ</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-6</td>
<td nowrap>デザイン QA</td>
<td>画面を、設計書の見た目の決まり（3-4）と見比べ、見た目と使いやすさ（Nielsen の 10 項目）で点検する。指摘を Issue に起票し、1 つ以上直して閉じる</td>
<td>点検の記録があり、指摘が Issue になっている。その Issue が、1 つ以上閉じている</td>
<td>点検の記録（<a href="design-qa.md"><code>docs/design-qa.md</code></a>）、Issues、修正</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-7</td>
<td nowrap>配備の高速化</td>
<td>承認を押してから配備が終わるまでの待ちを短くする（イメージを、承認の前に作る）。変えたあとの最初の配備で、時間を測る</td>
<td>承認のあとの配備の時間が、変える前の 4 分 17 秒より短くなり、その数字が <code>ops/README.md</code> に残っている</td>
<td><a href="adr/0023-build-images-before-approval.md">ADR-0023</a>、配備のワークフロー、<code>ops/README.md</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-8</td>
<td nowrap>ADR の棚卸し</td>
<td>ADR の状態と INDEX を見直す</td>
<td>INDEX が今の状態と合っている</td>
<td><code>docs/adr/</code></td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-9</td>
<td nowrap>README</td>
<td>README を、5 項目（アプリは何か、公開 URL、使い方、技術と構成、AI との協働）にし、画面写真を入れる</td>
<td>README が 5 項目そろう</td>
<td>README</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6-10</td>
<td nowrap>ウォークスルー</td>
<td>ドキュメントサイトに説明のページを足し、それを使って、企画・要件・設計と AI が書いたコードを、自分の言葉で説明する。修正できるかも確かめる</td>
<td>説明のページがドキュメントサイトで読める。その内容を、自分の言葉で説明できる</td>
<td>説明のページ（<a href="walkthrough.md"><code>docs/walkthrough.md</code></a>）</td>
<td nowrap align="center">☑</td>
</tr>
</table>

## 品質ゲート

<table>
<tr>
<th nowrap>No.</th>
<th nowrap>Stage</th>
<th width="480">受入条件（合格基準）</th>
<th nowrap>対応ステップ</th>
<th nowrap align="center">判定</th>
</tr>
<tr>
<td nowrap>1</td>
<td nowrap>Stage 1 企画</td>
<td>企画のドキュメントがある</td>
<td nowrap>1-2、1-4</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>2</td>
<td nowrap rowspan="2">Stage 2 要件定義</td>
<td>要件定義のドキュメントがある</td>
<td nowrap>2-1〜2-4、2-6〜2-8</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>3</td>
<td>独自: PRD がある。非機能要件の数字に、根拠・測定方法・見直しの時期がある</td>
<td nowrap>2-5、2-8</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>4</td>
<td nowrap rowspan="3">Stage 3 設計</td>
<td>設計のドキュメントがある</td>
<td nowrap>3-1〜3-8</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>5</td>
<td>独自: Design Doc がある。非機能要件の数字ごとに、達成の手段がある</td>
<td nowrap>3-3</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>6</td>
<td>独自: ドキュメントサイトで、文書と API 仕様が読める</td>
<td nowrap>1-6、3-8</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>7</td>
<td nowrap rowspan="9">Stage 4 MVP 開発</td>
<td>フロントエンドの画面が動作する</td>
<td nowrap>4-10</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>8</td>
<td>データベースを設計し、実際に作って使っている</td>
<td nowrap>3-1、3-6、3-7、4-3、4-4</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>9</td>
<td>Go の REST API が動作し、DB と連携している</td>
<td nowrap>4-6</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>10</td>
<td>認証で API を保護している</td>
<td nowrap>4-5、4-6</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>11</td>
<td>デプロイして URL でアクセスできる</td>
<td nowrap>4-11</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>12</td>
<td>サービス監視を設定し、状態を確認できている</td>
<td nowrap>4-12</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>13</td>
<td>外部サービスを活用している（デプロイ・監視など）</td>
<td nowrap>4-11、4-12</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>14</td>
<td>任意: AI 機能（Claude API）</td>
<td nowrap>4-8</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>15</td>
<td>独自: 非機能要件を実測し、仮の数字が残っていない</td>
<td nowrap>4-13</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>16</td>
<td nowrap rowspan="5">Stage 5 機能拡張</td>
<td>独自: 質問カタログ全体・需要予測・予測のグラフ・チャット画面がそろう</td>
<td nowrap>5-1〜5-4、5-6、5-8</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>17</td>
<td>独自: 表の並べ替え・CSV 保存、会話の履歴、ロール別の見える範囲がそろう</td>
<td nowrap>5-5、5-7、5-9</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>18</td>
<td>独自: ガイドと、答えのあとの次の質問の候補で、選ぶだけで、集計・予測の結果が AI なしで返る</td>
<td nowrap>5-10、5-11</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>19</td>
<td>独自: レジ・在庫・会員のシステムの DB の変更が、毎日、自動で BigQuery に写って集計され、アプリの DB に配られる。元の DB・集計・配りの、件数と合計が一致する</td>
<td nowrap>5-12、5-13、5-15〜5-21</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>20</td>
<td>独自: 月ごとの集計を、レポートと Excel で見られる。店長には担当の店舗だけが出る</td>
<td nowrap>5-14</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>21</td>
<td nowrap rowspan="4">Stage 6 検証と仕上げ</td>
<td>GitHub でバージョン管理し、Issue で管理している（指摘 → 起票 → 消化）</td>
<td nowrap>1-3、3-10、6-1、6-4</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>22</td>
<td>AI と協働して開発し、生成されたコードを自分で説明・修正できている（README に記載）</td>
<td nowrap>6-9、6-10</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>23</td>
<td>任意: セキュリティ・プライバシーの点検</td>
<td nowrap>6-2、6-3</td>
<td nowrap align="center">☑</td>
</tr>
<tr>
<td nowrap>24</td>
<td>独自: デザイン QA で画面を点検し、指摘を 1 つ以上直してある</td>
<td nowrap>6-6</td>
<td nowrap align="center">☑</td>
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
<td nowrap>1-5、4-5、4-6</td>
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
<tr>
<td nowrap>PRD・Design Doc</td>
<td>EC サイトを題材にした、企画から設計までの考え方と、PRD・Design Doc のひな形</td>
<td nowrap><a href="https://github.com/tmhashimoto/planning-docs">planning-docs（GitHub）</a></td>
<td nowrap>1-5、2-5、2-8、3-3、4-13</td>
</tr>
</table>
