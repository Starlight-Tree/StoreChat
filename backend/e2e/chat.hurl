# D-04 チャット。AI は e2e/fakeai の決まった返事に差し替える。データは fixture.sql。

# T-32: トークンがないと 401
POST {{base_url}}/chat
{
  "question": "月別の店舗売上を見せて"
}
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthorized"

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

# T-29: 返答文と、月と店舗ごとの結果が返る
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.message" == "月別・店舗別の売上です。"
jsonpath "$.result.kind" == "sales"
jsonpath "$.result.metric" == "sales_amount"
jsonpath "$.result.group_by[0]" == "month"
jsonpath "$.result.group_by[1]" == "store"
jsonpath "$.result.period.from" == "2026-09-01"
jsonpath "$.result.period.to" == "2026-11-30"
jsonpath "$.result.rows" count == 6
jsonpath "$.result.rows[0].store_name" == "新宿店"
jsonpath "$.result.rows[0].sales_amount" == 2600
jsonpath "$.result.rows[5].sales_amount" == 1800

# T-30: 断る質問は、種類と理由が返り、結果は入らない
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "競合店の売上は？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_no_data"
jsonpath "$.message" contains "競合店"
jsonpath "$.result" not exists

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "明日の天気は？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_out_of_scope"
jsonpath "$.message" isString
jsonpath "$.result" not exists

# T-217: あいさつは、断らずに案内を返す
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "こんにちは"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "guided"
jsonpath "$.message" contains "販売数の予測"
jsonpath "$.result" not exists

# T-31: 質問が空か、500 文字を超えると 400。500 文字は通る
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": ""
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{}
HTTP 400

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "あああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああ"
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "ああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああ"
}
HTTP 200

# T-33: AI を呼び出せないと 502
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "AI が止まっているときの質問"
}
HTTP 502
[Asserts]
jsonpath "$.code" == "ai_unavailable"
