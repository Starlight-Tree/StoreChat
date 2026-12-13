# D-15 ガイド API（ADR-0019）。データは fixture.sql（最終日 2026-11-30。11 月の売上は 新宿店 900・渋谷店 1,800）。
# AI は呼ばない。「どう計算した？」だけ、e2e/fakeai の決まった返事を使う。

GET {{base_url}}/catalog
HTTP 401

POST {{base_url}}/guide
{
  "topic": "sales",
  "group_by": ["store"],
  "period": "this_month"
}
HTTP 401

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

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{manager_email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
manager_idt: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{manager_idt}}"
}
HTTP 200
[Captures]
manager: jsonpath "$.token"

# T-119: 選択肢
GET {{base_url}}/catalog
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.data_period.from" == "2026-08-31"
jsonpath "$.data_period.to" == "2026-11-30"
jsonpath "$.stores" count == 2
jsonpath "$.stores[0].store_name" == "新宿店"
jsonpath "$.categories" count == 1
jsonpath "$.categories[0].category_name" == "飲料"
jsonpath "$.products" count == 2
jsonpath "$.products[0].product_name" == "牛乳 1L"
jsonpath "$.products[0].category_id" == 1

# T-124: 店長の選択肢には、担当の店舗だけが出る
GET {{base_url}}/catalog
Authorization: Bearer {{manager}}
HTTP 200
[Asserts]
jsonpath "$.stores" count == 1
jsonpath "$.stores[0].store_name" == "新宿店"
jsonpath "$.products" count == 2

# T-152: 店長の選択肢には担当の店舗の番号が付き、本部の選択肢には付かない
GET {{base_url}}/catalog
Authorization: Bearer {{manager}}
HTTP 200
[Asserts]
jsonpath "$.assigned_store_id" == 1

GET {{base_url}}/catalog
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.assigned_store_id" not exists

# 売上。会話の番号は、返ってくる
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["store"],
  "period": "this_month"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.message" == "店舗別の売上です。"
jsonpath "$.result.kind" == "sales"
jsonpath "$.result.rows" count == 2
jsonpath "$.result.rows[0].sales_amount" == 900
jsonpath "$.result.rows[1].sales_amount" == 1800

# 同じ会話に、続けて選ぶ
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "topic": "ranking",
  "period": "this_month",
  "n": 5
}
HTTP 200
[Asserts]
jsonpath "$.conversation_id" == "{{conversation}}"
jsonpath "$.result.kind" == "ranking"
jsonpath "$.result.top[0].sales_amount" == 2400

# T-121: 会話に足され、履歴から開け、「どう計算した？」が使える
GET {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.exchanges" count == 2
jsonpath "$.exchanges[0].question" == "売上を、店舗別に見る（今月）"
jsonpath "$.exchanges[0].reply.result.kind" == "sales"
jsonpath "$.exchanges[1].question" == "売れ筋・死に筋を見る（今月・上位 5 件）"

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "question": "どう計算した？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.result.kind" == "calculation"

# 月ごとの指標
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "stockouts",
  "month": "last_month"
}
HTTP 200
[Asserts]
jsonpath "$.result.kind" == "stockouts"

# T-127: 予測
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast",
  "product_id": 101,
  "days": 7
}
HTTP 200
[Asserts]
jsonpath "$.result.kind" == "forecast"
jsonpath "$.result.horizon_days" == 7
jsonpath "$.result.forecasts" count == 7
jsonpath "$.message" == "牛乳 1L の、7 日先までの販売数の予測です。"

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast_accuracy"
}
HTTP 200
[Asserts]
jsonpath "$.result.kind" == "forecast_accuracy"

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast",
  "product_id": 101,
  "days": 10
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast",
  "days": 7
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast",
  "product_id": 999,
  "days": 7
}
HTTP 404

# T-125: 一覧にない値と、組み合わせが合わない条件は 400
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "nonsense"
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_week"
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["hour", "product"],
  "period": "this_month"
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "compare": "previous_month",
  "period": "this_month"
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "ranking",
  "period": "this_month",
  "n": 7
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "inventory",
  "month": "2026-13"
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "inventory",
  "group_by": ["month"]
}
HTTP 400

# 店長: 担当の店舗だけ。リピート率と、ほかの店舗の予測は 403
POST {{base_url}}/guide
Authorization: Bearer {{manager}}
{
  "topic": "sales",
  "group_by": ["store"],
  "period": "this_month"
}
HTTP 200
[Asserts]
jsonpath "$.result.rows" count == 1
jsonpath "$.result.rows[0].sales_amount" == 900
jsonpath "$.store_scope.store_name" == "新宿店"

POST {{base_url}}/guide
Authorization: Bearer {{manager}}
{
  "topic": "repeat",
  "month": "last_month"
}
HTTP 403

POST {{base_url}}/guide
Authorization: Bearer {{manager}}
{
  "topic": "forecast",
  "product_id": 101,
  "store_id": 2,
  "days": 7
}
HTTP 403
