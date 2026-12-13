# C-17 続きの質問（docs/adr/0027-follow-up-context.md）。AI は e2e/fakeai の決まった返事。データは fixture.sql（最終日 2026-11-30）。
# 偽の AI は、「先月は？」に、直前の集計が渡っていれば、その切り口のまま期間を先月にした集計を返し、渡っていなければ聞き返す。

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

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
[Asserts]
jsonpath "$.outcome" == "answered"

# T-167: 続きの質問は、直前の切り口（月・店舗）を引き継ぎ、期間だけを先月（10 月）に差し替える
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "先月は？",
  "conversation_id": "{{conversation}}"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.conversation_id" == "{{conversation}}"
jsonpath "$.result.kind" == "sales"
jsonpath "$.result.group_by" count == 2
jsonpath "$.result.group_by[0]" == "month"
jsonpath "$.result.group_by[1]" == "store"
jsonpath "$.result.period.from" == "2026-10-01"
jsonpath "$.result.period.to" == "2026-10-31"

# 会話の番号がないと、続きにならない（偽の AI は聞き返す）
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "先月は？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "clarify"
jsonpath "$.result" not exists
