# C-10 「どう計算した？」。AI は e2e/fakeai の決まった返事。データは fixture.sql。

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

# T-102: 会話の番号を送らないと、新しい番号が返る
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
[Asserts]
jsonpath "$.conversation_id" matches /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/

# 同じ番号を付けて聞くと、直前の結果の計算方法が返る
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "どう計算した？",
  "conversation_id": "{{conversation}}"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.conversation_id" == "{{conversation}}"
jsonpath "$.result.kind" == "calculation"
jsonpath "$.result.conditions[0].label" == "指標"
jsonpath "$.result.conditions[2].value" == "2026-09-01 〜 2026-11-30"
jsonpath "$.result.data_period.from" == "2026-08-31"
jsonpath "$.result.data_period.to" == "2026-11-30"
jsonpath "$.result.updated_on" == "2026-12-01"

# 番号を付けないと別の会話なので、説明する結果がない
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "どう計算した？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "clarify"
jsonpath "$.result" not exists
jsonpath "$.conversation_id" != "{{conversation}}"

# 番号の形が違うと 400
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "どう計算した？",
  "conversation_id": "abc"
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"
