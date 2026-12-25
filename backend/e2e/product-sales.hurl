# 商品で絞った売上（ADR-0071）。データは fixture.sql（牛乳 1L = 101、緑茶 500ml = 102）。
# 牛乳 1L の売上は、9 月 3,000・10 月 1,400・11 月 2,400。質問の答えは、e2e/fakeai の決まった選択を使う。

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{email}}",
  "password": "{{password}}",
  "returnSecureToken": true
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

# T-559: 選んだ商品の売上と、絞った商品が返る
GET {{base_url}}/sales?group_by=month&product_ids=101
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.rows" count == 3
jsonpath "$.rows[0].sales_amount" == 3000
jsonpath "$.rows[1].sales_amount" == 1400
jsonpath "$.rows[2].sales_amount" == 2400
jsonpath "$.product_filter.label" == "牛乳 1L"
jsonpath "$.product_filter.products" count == 1
jsonpath "$.product_filter.products[0].product_id" == 101
jsonpath "$.product_filter.word" not exists

GET {{base_url}}/sales?group_by=month&product_ids=101,102
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.rows[0].sales_amount" == 3600
jsonpath "$.product_filter.label" == "2 商品"

# 絞らなければ、絞った商品は入らない
GET {{base_url}}/sales?group_by=month
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.product_filter" not exists

# T-559: ない番号・数でない番号・時間帯との組み合わせは 400
GET {{base_url}}/sales?group_by=month&product_ids=101,999
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/sales?group_by=month&product_ids=milk
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales?group_by=hour&product_ids=101
Authorization: Bearer {{token}}
HTTP 400

# T-560: 質問でも、商品で絞った売上が返る。切り口と期間がなければ、月別の直近 3 か月
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "牛乳の売上は？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.message" == "牛乳 1L の、月別の売上です。"
jsonpath "$.result.rows" count == 3
jsonpath "$.result.rows[0].sales_amount" == 3000
jsonpath "$.result.period.from" == "2026-09-01"
jsonpath "$.result.product_filter.label" == "牛乳 1L"
jsonpath "$.note" not exists
jsonpath "$.choices" not exists

# T-560: ガイドに商品の番号を送ると、同じ数字になる
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_3_months",
  "product_ids": [101],
  "product_word": "牛乳"
}
HTTP 200
[Asserts]
jsonpath "$.message" == "牛乳 1L の、月別の売上です。"
jsonpath "$.result.rows" count == 3
jsonpath "$.result.rows[2].sales_amount" == 2400

# 日付の期間も送れる
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "from": "2026-10-01",
  "to": "2026-10-31",
  "product_ids": [101]
}
HTTP 200
[Asserts]
jsonpath "$.result.rows" count == 1
jsonpath "$.result.rows[0].sales_amount" == 1400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_3_months",
  "product_ids": [101, 102]
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_3_months",
  "product_ids": [999]
}
HTTP 404

# T-568: 商品の番号が空なら、絞らない全商品の売上を返さずに断る
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_3_months",
  "product_ids": []
}
HTTP 400

# T-568: 空白だけの言葉も断る（「牛乳 1L」の名前には、空白が入っている）
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_3_months",
  "product_ids": [101],
  "product_word": " "
}
HTTP 400
