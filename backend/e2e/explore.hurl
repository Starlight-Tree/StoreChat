# D-22 用意した集計で答えられない質問を調べる（docs/adr/0072-bigquery-fallback.md）。Claude と調べる AI は、e2e/fakeai の決まった返事。

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
token_id: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{token_id}}"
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
manager_id: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{manager_id}}"
}
HTTP 200
[Captures]
manager: jsonpath "$.token"

# T-577: 用意していない集計は、まず断る。調べられる印が付く
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "店舗の立地ごとの、今月の客単価は？"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
answer: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.outcome" == "refused_out_of_scope"
jsonpath "$.can_explore" == true
jsonpath "$.result" not exists

# ログインしていなければ 401、店長は 403
POST {{base_url}}/chat/explore
{
  "conversation_id": "{{conversation}}",
  "answer_id": {{answer}}
}
HTTP 401

POST {{base_url}}/chat/explore
Authorization: Bearer {{manager}}
{
  "conversation_id": "{{conversation}}",
  "answer_id": {{answer}}
}
HTTP 403

# 断りの番号を送ると、表と SQL が返る
POST {{base_url}}/chat/explore
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "answer_id": {{answer}}
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.message" == "確かめていない答えです。用意した集計に無いので、AI が SQL を書いて調べました。"
jsonpath "$.answer_id" == {{answer}}
jsonpath "$.conversation_id" == "{{conversation}}"
jsonpath "$.can_explore" not exists
jsonpath "$.result.kind" == "exploration"
jsonpath "$.result.period.from" == "2026-11-01"
jsonpath "$.result.period.to" == "2026-11-30"
jsonpath "$.result.columns" count == 2
jsonpath "$.result.columns[1].name" == "客単価"
jsonpath "$.result.columns[1].type" == "number"
jsonpath "$.result.rows[0][0]" == "駅前"
jsonpath "$.result.rows[0][1]" == "1312.7"
jsonpath "$.result.truncated" == false
jsonpath "$.result.sql" contains "SELECT"

# 過去の会話でも、断りが、調べた答えに替わっている
GET {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.exchanges" count == 1
jsonpath "$.exchanges[0].reply.outcome" == "answered"
jsonpath "$.exchanges[0].reply.result.kind" == "exploration"

# 同じ質問は、もう調べない。ない番号も 404
POST {{base_url}}/chat/explore
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "answer_id": {{answer}}
}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# 調べた答えは、A3 のレポートにできない
POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "answer_id": {{answer}}
}
HTTP 400

# T-576: 「どう計算した？」は、AI が SQL を書いて調べたことを答える
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "どう計算した？",
  "conversation_id": "{{conversation}}"
}
HTTP 200
[Asserts]
jsonpath "$.result.kind" == "calculation"
jsonpath "$.result.conditions[0].label" == "調べ方"
jsonpath "$.result.conditions[1].value" == "2026-11-01 〜 2026-11-30"

# T-572: 調べられなければ 502。先の断りが、会話に残る
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "調べても答えられない質問"
}
HTTP 200
[Captures]
other: jsonpath "$.conversation_id"
failed: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.can_explore" == true

POST {{base_url}}/chat/explore
Authorization: Bearer {{token}}
{
  "conversation_id": "{{other}}",
  "answer_id": {{failed}}
}
HTTP 502
[Asserts]
jsonpath "$.code" == "ai_unavailable"

GET {{base_url}}/conversations/{{other}}
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.exchanges[0].reply.outcome" == "refused_out_of_scope"

# T-569・T-570: 競合店の質問と、店長の質問には、印が付かない
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "競合店の売上は？"
}
HTTP 200
[Asserts]
jsonpath "$.can_explore" not exists

POST {{base_url}}/chat
Authorization: Bearer {{manager}}
{
  "question": "店舗の立地ごとの、今月の客単価は？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_out_of_scope"
jsonpath "$.can_explore" not exists
