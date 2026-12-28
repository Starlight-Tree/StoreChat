# D-04 確かめ済みの質問と、店舗 1 つに絞った答え（docs/adr/0084-verified-questions.md）。データは fixture.sql（最終日 2026-11-30）。
# 11 月の売上は、新宿店が 牛乳 600・緑茶 300、渋谷店が 牛乳 1,800。
# 本部の人は、このファイルだけで使う Google の人。email の人の 1 日 100 問を、画面のテストの分まで使い切らないように分ける。
# 下の、上位 10 件を聞く質問は、偽の AI（e2e/fakeai）が知らない文なので、AI を呼んでいれば「質問の意味が分かりませんでした」になる。

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=any
{
  "postBody": "id_token=%7B%22sub%22%3A%22google-verified%22%2C%22email%22%3A%22verified%40example.com%22%2C%22email_verified%22%3Atrue%7D&providerId=google.com",
  "requestUri": "http://localhost",
  "returnSecureToken": true,
  "returnIdpCredential": true
}
HTTP 200
[Captures]
id_token: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{id_token}}"
}
HTTP 200
[Captures]
token: jsonpath "$.token"

# T-707: 登録した質問は、AI を呼ばずに答える。空白と全角半角と終わりの言い方が違っても、同じ
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "2026 年 11 月の売れ筋と死に筋の上位 10 件を教えて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.message" == "2026年11月の、売れ筋と死に筋の商品です。"
jsonpath "$.result.kind" == "ranking"
jsonpath "$.result.top[0].sales_amount" == 2400
jsonpath "$.store_scope" not exists

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "２０２６年１１月の売れ筋と死に筋の上位１０件を見せてください。"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.result.top[0].sales_amount" == 2400

# T-708: 件数を変えた質問は、登録した質問ではないので、AI に読ませる
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "2026 年 11 月の売れ筋と死に筋の上位 5 件を教えて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_invalid"
jsonpath "$.result" not exists

# T-708: 登録した「月別の店舗売上を見せて」の言い換えは、AI が読み、同じ集計で答える
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "毎月の、店ごとの売上を表にして"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.message" == "月別・店舗別の売上です。"
jsonpath "$.result.kind" == "sales"
jsonpath "$.result.period.from" == "2026-09-01"
jsonpath "$.result.period.to" == "2026-11-30"
jsonpath "$.result.rows" count == 6
jsonpath "$.result.rows[0].store_name" == "新宿店"
jsonpath "$.result.rows[0].sales_amount" == 2600
jsonpath "$.result.rows[5].sales_amount" == 1800

# T-711: 店舗を入れると、その店舗だけの答えになる
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "2026 年 11 月の渋谷店の売れ筋と死に筋の上位 10 件を教えて"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
answer: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.message" == "渋谷店の2026年11月の、売れ筋と死に筋の商品です。"
jsonpath "$.store_scope.store_id" == 2
jsonpath "$.store_scope.store_name" == "渋谷店"
jsonpath "$.result.top" count == 1
jsonpath "$.result.top[0].sales_amount" == 1800

# T-711: 計算の条件と、A3 のレポートも、同じ店舗だけ
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "どう計算した？",
  "conversation_id": "{{conversation}}"
}
HTTP 200
[Asserts]
jsonpath "$.result.kind" == "calculation"
jsonpath "$.result.conditions[*].value" contains "渋谷店だけ"

POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "answer_id": {{answer}}
}
HTTP 200
[Asserts]
jsonpath "$.facts[1].text" == "渋谷店だけ"
jsonpath "$.table.rows[0][2]" == "1,800"

# T-711: 在庫・欠品・客単価も、その店舗だけ。比べた売上は、前年のデータが無いので、結論の文が付かない
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "2026 年 11 月に渋谷店で欠品が多い商品を教えて"
}
HTTP 200
[Asserts]
jsonpath "$.message" == "渋谷店の2026年11月の、欠品が多い商品です。"
jsonpath "$.store_scope.store_name" == "渋谷店"

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "2026 年 11 月の渋谷店の客数と客単価を教えて"
}
HTTP 200
[Asserts]
jsonpath "$.result.kind" == "spend"
jsonpath "$.store_scope.store_name" == "渋谷店"

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "2026 年 11 月の渋谷店の売上を、前年の同じ月と比べて"
}
HTTP 200
[Asserts]
jsonpath "$.message" == "渋谷店の売上と、前年同月比です。"
jsonpath "$.result.rows" count == 1
jsonpath "$.result.rows[0].sales_amount" == 1800
jsonpath "$.store_scope.store_name" == "渋谷店"

# T-711: 商品の候補から選んだ売上も、店舗で絞れる。ない店舗は 404、商品のない売上に店舗は 400
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "this_month",
  "product_ids": [101],
  "product_word": "牛乳",
  "store_id": 2
}
HTTP 200
[Asserts]
jsonpath "$.message" == "渋谷店の牛乳 1L の、月別の売上です。"
jsonpath "$.store_scope.store_name" == "渋谷店"
jsonpath "$.result.rows[0].sales_amount" == 1800

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "this_month",
  "product_ids": [101],
  "store_id": 99
}
HTTP 404

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "this_month",
  "store_id": 2
}
HTTP 400

# 店長: 担当の店舗は答え、ほかの店舗は、登録した質問でも断る
POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{manager_email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
manager_id: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{manager_id}}"
}
HTTP 200
[Captures]
manager: jsonpath "$.token"

POST {{base_url}}/chat
Authorization: Bearer {{manager}}
{
  "question": "2026 年 11 月の新宿店の売れ筋と死に筋の上位 10 件を教えて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.store_scope.store_name" == "新宿店"
jsonpath "$.result.top[0].sales_amount" == 600

POST {{base_url}}/chat
Authorization: Bearer {{manager}}
{
  "question": "2026 年 11 月の渋谷店の売れ筋と死に筋の上位 10 件を教えて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_out_of_scope"
jsonpath "$.message" == "見られるのは、担当の店舗のデータだけです。"
jsonpath "$.result" not exists
