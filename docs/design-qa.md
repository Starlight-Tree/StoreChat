# デザイン QA の記録

作った画面を、[見た目の決まり](design.md#見た目)と見比べて点検し、指摘を直した記録。2026-12-12。[ロードマップ](roadmap.md)の 6-5。

## 点検のしかた

| 項目 | 内容 |
|---|---|
| 対象 | S-01 ログインと S-02 質問の、15 の状態（空、待ち、グラフ、表、計算方法、予測、ランキング、断り、聞き返し、失敗、長い入力、フォーカスの位置など） |
| 環境 | 手元で動かした画面（偽の AI）。Chromium、1280×800 |
| 見た目 | 余白・文字・色・そろえ・部品の状態。同じ作者の [MixSim](https://github.com/Starlight-Tree/MixSim) とも見比べた |
| 使いやすさ | Nielsen の 10 項目 |
| 自動検査で見つからない所 | キーボードの順番、言葉、待ちとエラーの見え方、画面の読み上げ |
| 分担 | AI が画面を撮って、指摘だけを出す。直す範囲は人が決め、直した画面も人が見て確かめる |

## 指摘

14 件を Issue にして、全部直した。重さは、中が 6 件、低が 8 件。

| No. | 指摘 | 重さ | 直し方 | Issue |
|---|---|---|---|---|
| 1 | 見た目と画面の枠が、MixSim とそろっていない | 中 | 上の帯をなくし、畳める左の欄にする。色・字体・形・フォーカスをそろえ、ダークモードを足す | [#50](https://github.com/Starlight-Tree/StoreChat/issues/50) |
| 2 | Tab キーで、入力欄まで遠い | 中 | 最初に「質問の入力へ移動」のリンクを置く | [#51](https://github.com/Starlight-Tree/StoreChat/issues/51) |
| 3 | 入力欄が 1 行で、長い質問の前が見えない。500 文字の上限も分からない | 中 | 高さが伸びる複数行にし、残り 50 文字から残りの数を出す | [#52](https://github.com/Starlight-Tree/StoreChat/issues/52) |
| 4 | 履歴に同じ題が並び、見分けられない | 中 | 題の下に、最後に質問した日時を出す | [#53](https://github.com/Starlight-Tree/StoreChat/issues/53) |
| 5 | 聞き返しが、断りと同じ橙色で、失敗に見える | 中 | 聞き返しは灰色にする | [#54](https://github.com/Starlight-Tree/StoreChat/issues/54) |
| 6 | 読み上げの範囲が会話の全部で、表の数字まで読まれうる | 中 | 読み上げるのは、待ちの表示・答えの文・失敗だけにする | [#55](https://github.com/Starlight-Tree/StoreChat/issues/55) |
| 7 | 回答の失敗が、赤い文字 1 行だけ | 低 | 薄い赤の地と枠で囲む | [#56](https://github.com/Starlight-Tree/StoreChat/issues/56) |
| 8 | 待ちの表示が、止まった文字だけ | 低 | 点が動くようにする（動きを減らす設定では止める） | [#57](https://github.com/Starlight-Tree/StoreChat/issues/57) |
| 9 | 日本語が、語の途中で改行する | 低 | 語の切れ目で改行する（`word-break: auto-phrase`） | [#58](https://github.com/Starlight-Tree/StoreChat/issues/58) |
| 10 | 期間の書き方が 2 通りある（「〜」の前後の空白） | 低 | 空白ありにそろえる | [#59](https://github.com/Starlight-Tree/StoreChat/issues/59) |
| 11 | 予測の当たり具合が、項目と値を空白だけで区切っている | 低 | 「項目: 値」の形にする | [#60](https://github.com/Starlight-Tree/StoreChat/issues/60) |
| 12 | ページの題が、どの画面も同じ | 低 | 画面の名前を入れる（「ログイン - StoreChat」） | [#61](https://github.com/Starlight-Tree/StoreChat/issues/61) |
| 13 | 字体を、名前で指定しているだけで、読み込んでいない | 低 | Inter と Noto Sans JP を、画面のサーバーから配る | [#62](https://github.com/Starlight-Tree/StoreChat/issues/62) |
| 14 | 新しい答えへのなめらかな送りが、動きを減らす設定でも動く | 低 | 設定に従って止める | [#63](https://github.com/Starlight-Tree/StoreChat/issues/63) |

## 直す前と、直したあと

| 直す前 | 直したあと | 直したあと（ダーク） |
|---|---|---|
| ![直す前の質問の画面。上に帯があり、質問はティールの吹き出し](images/design-qa-before.png) | ![直したあとの質問の画面。左の欄にアプリ名とアカウントがあり、質問は灰色の吹き出し](images/design-qa-after.png) | ![直したあとの質問の画面（ダーク）](images/design-qa-after-dark.png) |

## 直したあとの確認

| 確かめたこと | 方法 | 結果 |
|---|---|---|
| 指摘ごとの動き（スキップリンク、Enter と Shift+Enter、変換中の Enter、残りの文字数、テーマの切り替え、欄の開閉、読み上げの範囲など 25 項目） | Playwright で操作して、ライトとダークの両方を撮る | すべて合った |
| 足したテスト（[テストリスト](test-list.md)の T-111〜T-115）と、既存のテスト | `scripts/e2e.sh` | すべて通った |
| 自動検査（WCAG の A・AA） | T-116・T-117（axe） | 違反 0（[実測](nfr-measurement.md)の N-12） |
| 見た目 | 人が、手元の画面で見る | OK |

## 直さなかった点

| 点 | 理由 |
|---|---|
| ランキングの「死に筋」の棒が、細くて見えない | 売れ筋と同じ目盛りにして、差を見せるため |
| ログインに失敗すると、カードが少し上へ動く | 失敗の文の分だけ、中央のカードが伸びるため。操作には影響しない |
