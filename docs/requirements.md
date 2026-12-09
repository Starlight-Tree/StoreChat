# 要件定義

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>分類</th>
<th>機能</th>
<th width="40%">要件</th>
<th>由来</th>
<th nowrap>MVP</th>
<th nowrap>Step</th>
</tr>
<tr>
<td nowrap>A-01</td>
<td nowrap>ログイン</td>
<td>ログイン</td>
<td>認証情報を入力して送信し、ログインできる</td>
<td>流れ（ログイン）</td>
<td nowrap align="center">✓</td>
<td nowrap>4-10</td>
</tr>
<tr>
<td nowrap>A-02</td>
<td nowrap>ログイン</td>
<td>ログインエラーの表示</td>
<td>認証情報が違うとき、違うことが分かる</td>
<td>流れ（ログイン）</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>A-03</td>
<td nowrap>ログイン</td>
<td>ログアウト・期限切れ</td>
<td>ログアウトできる。トークンの期限が切れたときは、ログイン画面に戻される</td>
<td>流れ（ログイン）</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>B-01</td>
<td nowrap>質問・結果</td>
<td>結果を表で見る</td>
<td>集計の結果を表で見られる</td>
<td>全シナリオ</td>
<td nowrap align="center">✓</td>
<td nowrap>4-10</td>
</tr>
<tr>
<td nowrap>B-02</td>
<td nowrap>質問・結果</td>
<td>根拠を見る</td>
<td>期間と集計の条件を、結果と一緒に見られる</td>
<td>全シナリオ</td>
<td nowrap align="center">✓</td>
<td nowrap>4-10</td>
</tr>
<tr>
<td nowrap>C-01</td>
<td nowrap>チャット</td>
<td>文章で質問する</td>
<td>入力欄に文章で質問を入力して送れる</td>
<td>流れ（質問を入力する）</td>
<td nowrap align="center">✓</td>
<td nowrap>4-10</td>
</tr>
<tr>
<td nowrap>C-02</td>
<td nowrap>チャット</td>
<td>回答を読む</td>
<td>質問への答えを、文章で読める</td>
<td>シナリオ 1〜3</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>C-03</td>
<td nowrap>チャット</td>
<td>集計をグラフで見る</td>
<td>集計をグラフで見られ、根拠の表も見られる</td>
<td>シナリオ 1・3</td>
<td nowrap align="center"></td>
<td nowrap>5-5</td>
</tr>
<tr>
<td nowrap>C-04</td>
<td nowrap>チャット</td>
<td>予測をグラフで見る</td>
<td>実績と予測を並べたグラフと、根拠の表を見られる</td>
<td>シナリオ 2</td>
<td nowrap align="center"></td>
<td nowrap>5-5</td>
</tr>
<tr>
<td nowrap>C-05</td>
<td nowrap>チャット</td>
<td>続けて質問する</td>
<td>同じ画面で、質問を重ねられる</td>
<td>流れ（続けて質問する）</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>C-06</td>
<td nowrap>チャット</td>
<td>待ち・エラーの表示</td>
<td>回答を待っている間と、失敗したときの状態が分かる</td>
<td>LLM の待ち時間</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>C-07</td>
<td nowrap>チャット</td>
<td>断りの表示</td>
<td>範囲外・データなし・不正入力・上限超過の質問は、理由つきで断られる</td>
<td>シナリオ 3</td>
<td nowrap align="center">✓</td>
<td nowrap>4-8、4-10、5-1</td>
</tr>
<tr>
<td nowrap>C-08</td>
<td nowrap>チャット</td>
<td>質問の例を出す</td>
<td>空の画面で、聞ける質問の例を見られる</td>
<td>シナリオ 3（断る）</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>C-09</td>
<td nowrap>チャット</td>
<td>聞き返す</td>
<td>期間や対象が曖昧な質問には、聞き返される</td>
<td>流れ（質問を解釈する）</td>
<td nowrap align="center"></td>
<td nowrap>4-8</td>
</tr>
<tr>
<td nowrap>C-10</td>
<td nowrap>チャット</td>
<td>計算方法を見る</td>
<td>「どう計算した？」と聞くと、集計の条件・使ったデータの範囲・更新日の説明を読める</td>
<td>提供価値（根拠）</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>C-11</td>
<td nowrap>チャット</td>
<td>表の並べ替え・CSV 保存</td>
<td>結果の表を並べ替え、CSV で保存できる</td>
<td>シナリオ 3（報告）</td>
<td nowrap align="center"></td>
<td nowrap>未割当</td>
</tr>
<tr>
<td nowrap>C-12</td>
<td nowrap>チャット</td>
<td>会話の履歴</td>
<td>過去の会話を見返せ、新しい会話を始められる</td>
<td>流れ（続けて質問する）</td>
<td nowrap align="center"></td>
<td nowrap>未割当</td>
</tr>
<tr>
<td nowrap>C-13</td>
<td nowrap>チャット</td>
<td>予測の精度を見る</td>
<td>予測と一緒に、過去の予測の当たり具合（ベースラインとの比較）を見られる</td>
<td>ペルソナ 2</td>
<td nowrap align="center"></td>
<td nowrap>5-6</td>
</tr>
<tr>
<td nowrap>D-01</td>
<td nowrap>システム</td>
<td>認証 API</td>
<td>ログインしてトークンを得られる。トークンがない・誤りのときは 401 が返る</td>
<td>流れ（ログイン）</td>
<td nowrap align="center">✓</td>
<td nowrap>4-5</td>
</tr>
<tr>
<td nowrap>D-02</td>
<td nowrap>システム</td>
<td>集計 API（質問 1 つ）</td>
<td>月別の店舗売上を取得できる</td>
<td>シナリオ 3 の一部</td>
<td nowrap align="center">✓</td>
<td nowrap>4-6</td>
</tr>
<tr>
<td nowrap>D-03</td>
<td nowrap>システム</td>
<td>売上の集計の拡張</td>
<td>月・時間帯・地域・店舗・商品の切り口で、売上を集計できる</td>
<td>シナリオ 1・3</td>
<td nowrap align="center"></td>
<td nowrap>5-1</td>
</tr>
<tr>
<td nowrap>D-04</td>
<td nowrap>システム</td>
<td>質問の解釈</td>
<td>文章の質問を、集計・予測 API の呼び出しに変換できる</td>
<td>流れ（質問を解釈する）</td>
<td nowrap align="center">✓</td>
<td nowrap>4-8</td>
</tr>
<tr>
<td nowrap>D-05</td>
<td nowrap>システム</td>
<td>予測 API</td>
<td>商品×店舗の日次売上の予測を、28 日先まで取得できる</td>
<td>シナリオ 2</td>
<td nowrap align="center"></td>
<td nowrap>5-2〜5-4</td>
</tr>
<tr>
<td nowrap>D-06</td>
<td nowrap>システム</td>
<td>利用上限</td>
<td>LLM の利用回数・費用の上限を設定でき、超えた質問は断られる</td>
<td>LLM の費用（2-6 で詳細）</td>
<td nowrap align="center">✓</td>
<td nowrap>4-9</td>
</tr>
<tr>
<td nowrap>D-07</td>
<td nowrap>システム</td>
<td>在庫の集計</td>
<td>在庫・回転率・販売率・欠品を集計できる</td>
<td>plan.md、ヒアリング</td>
<td nowrap align="center"></td>
<td nowrap>5-1</td>
</tr>
<tr>
<td nowrap>D-08</td>
<td nowrap>システム</td>
<td>顧客の集計</td>
<td>客数・客単価・リピートを集計できる</td>
<td>plan.md、ヒアリング</td>
<td nowrap align="center"></td>
<td nowrap>5-1</td>
</tr>
<tr>
<td nowrap>D-09</td>
<td nowrap>システム</td>
<td>比較</td>
<td>前月比・前年同月比・店舗間で比較できる</td>
<td>シナリオ 1</td>
<td nowrap align="center"></td>
<td nowrap>5-1</td>
</tr>
<tr>
<td nowrap>D-10</td>
<td nowrap>システム</td>
<td>ランキング</td>
<td>売れ筋・死に筋の上位 N 件を出せる</td>
<td>ヒアリング</td>
<td nowrap align="center"></td>
<td nowrap>5-1</td>
</tr>
<tr>
<td nowrap>D-11</td>
<td nowrap>システム</td>
<td>ロール別の見える範囲</td>
<td>店長は自店舗のデータだけ、本部は全店舗のデータを見られる</td>
<td>ペルソナ</td>
<td nowrap align="center"></td>
<td nowrap>未割当</td>
</tr>
<tr>
<td nowrap>D-12</td>
<td nowrap>システム</td>
<td>質問ログ</td>
<td>誰が・いつ・何を聞き、どう答えたかと、LLM の費用が記録され、あとで確認できる</td>
<td>利用上限、監査</td>
<td nowrap align="center"></td>
<td nowrap>4-9</td>
</tr>
<tr>
<td nowrap>D-13</td>
<td nowrap>システム</td>
<td>期間の解釈</td>
<td>「今月」「先月」「直近 4 週」を、データの最終日を基準にした期間に変換できる</td>
<td>シナリオ 1・2</td>
<td nowrap align="center"></td>
<td nowrap>4-8</td>
</tr>
<tr>
<td nowrap>D-14</td>
<td nowrap>システム</td>
<td>名前の対応づけ</td>
<td>質問の店舗名・商品名・地域名を、データの ID に対応づけられる</td>
<td>流れ（質問を解釈する）</td>
<td nowrap align="center"></td>
<td nowrap>4-8</td>
</tr>
</table>

## 非機能要件

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>分類</th>
<th width="60%">要件</th>
<th nowrap>由来</th>
<th nowrap>Step</th>
</tr>
<tr>
<td nowrap>N-01</td>
<td nowrap>正確さ</td>
<td>回答に出す数字は、集計 API の結果と一致する。LLM は数字を計算・推測しない</td>
<td nowrap>提案</td>
<td nowrap>4-6、4-8</td>
</tr>
<tr>
<td nowrap>N-02</td>
<td nowrap>正確さ</td>
<td>質問カタログの質問を evals にかけ、期待する答えになった割合が 90% 以上（仮）</td>
<td nowrap>提案</td>
<td nowrap>4-7</td>
</tr>
<tr>
<td nowrap>N-03</td>
<td nowrap>応答時間</td>
<td>質問を送ってから回答が出るまで、通常 10 秒以内（仮）</td>
<td nowrap>提案</td>
<td nowrap>4-8</td>
</tr>
<tr>
<td nowrap>N-04</td>
<td nowrap>LLM の費用</td>
<td>1 日の費用は 100 円まで、1 ユーザーは 1 日 30 回まで（仮）。超えた質問は、LLM を呼ばずに断る</td>
<td nowrap>機能 D-04</td>
<td nowrap>4-9</td>
</tr>
<tr>
<td nowrap>N-05</td>
<td nowrap>認証</td>
<td>ログインしたユーザーだけが API を使える（トークン認証）。トークンがない・誤りのときは 401。トークンには期限があり、切れたらログイン画面に戻る</td>
<td nowrap>前提条件</td>
<td nowrap>4-5</td>
</tr>
<tr>
<td nowrap>N-06</td>
<td nowrap>認証</td>
<td>パスワードは、ハッシュ化して保存する。平文では保存しない</td>
<td nowrap>提案</td>
<td nowrap>4-5</td>
</tr>
<tr>
<td nowrap>N-07</td>
<td nowrap>公開範囲</td>
<td>URL は公開する（Cloud Run）。質問できるのは、ログインしたユーザーだけ</td>
<td nowrap>前提条件</td>
<td nowrap>4-11</td>
</tr>
<tr>
<td nowrap>N-08</td>
<td nowrap>データの扱い</td>
<td>顧客は架空で、個人情報は含めない。M5 は、ライセンスを確かめてから使う</td>
<td nowrap>企画書</td>
<td nowrap>3-3、4-4</td>
</tr>
<tr>
<td nowrap>N-09</td>
<td nowrap>データの扱い</td>
<td>リポジトリは公開なので、API キー・パスワード・DB の接続情報は、リポジトリに入れない。環境変数などで渡す</td>
<td nowrap>提案</td>
<td nowrap>4-11</td>
</tr>
</table>

## 対象外

- スマートフォン向けの画面（スマートフォンの幅への最適化）。PC のブラウザで使う。
- 店舗・商品・在庫・顧客のマスタ管理（登録・編集・削除の画面）。データは、スクリプトで DB に取り込む（4-4）。
- POS・在庫システムとの連携（自動の取り込み）。

## 受入条件（MVP）

<table width="100%">
<tr>
<th nowrap>No.</th>
<th nowrap>機能</th>
<th>受入条件</th>
<th nowrap align="center">判定</th>
</tr>
<tr>
<td nowrap>A-01</td>
<td nowrap>ログイン</td>
<td>ログイン画面で、登録済みのテスト用ユーザーの正しい認証情報を送信すると、質問画面に移る</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap rowspan="2">B-01</td>
<td nowrap rowspan="2">結果を表で見る</td>
<td>結果が、月と店舗ごとの行を持つ表で出る</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td>売上の値が、既知のデータから計算した値と一致する</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>B-02</td>
<td nowrap>根拠を見る</td>
<td>結果に、集計の期間と条件（指標: 売上、切り口: 月・店舗）が一緒に出る</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>C-01</td>
<td nowrap>文章で質問する</td>
<td>入力欄に「月別の店舗売上」と書いて送ると、結果の表が表示される</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>C-07</td>
<td nowrap>断りの表示</td>
<td>集計できない質問（例: 競合店の売上）には、理由つきで断られ、表は出ない</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap rowspan="2">D-01</td>
<td nowrap rowspan="2">認証 API</td>
<td>正しい認証情報でログインすると、200 とトークンが返る</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td>誤った認証情報だと、401 が返る</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap rowspan="2">D-02</td>
<td nowrap rowspan="2">集計 API</td>
<td>トークン付きで月別の店舗売上を取得すると、200 と、既知のデータどおりの値が返る</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td>トークンなしだと、401 が返る</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>D-04</td>
<td nowrap>質問の解釈</td>
<td>「月別の店舗売上を見せて」が、集計 API の呼び出しに変換される</td>
<td nowrap align="center">☐</td>
</tr>
<tr>
<td nowrap>D-06</td>
<td nowrap>利用上限</td>
<td>上限を超えた質問は、LLM を呼ばずに断られる</td>
<td nowrap align="center">☐</td>
</tr>
</table>
