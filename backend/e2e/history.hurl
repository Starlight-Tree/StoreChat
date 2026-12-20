# C-12 会話の履歴。AI は e2e/fakeai の決まった返事。manager_email は、別の人として使う。

GET {{base_url}}/conversations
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
other_idt: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{other_idt}}"
}
HTTP 200
[Captures]
other: jsonpath "$.token"

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
# T-220: 返事に、かかった時間が付く
elapsed: jsonpath "$.elapsed_ms"
[Asserts]
jsonpath "$.elapsed_ms" >= 0

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "競合店の売上は？",
  "conversation_id": "{{conversation}}"
}
HTTP 200

# 新しい順の一覧。題名は、最初の質問
GET {{base_url}}/conversations
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.conversations[0].conversation_id" == "{{conversation}}"
jsonpath "$.conversations[0].title" == "月別の店舗売上を見せて"

# 開くと、返した答えが、聞いた順にそのまま出る
GET {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.exchanges" count == 2
jsonpath "$.exchanges[0].question" == "月別の店舗売上を見せて"
jsonpath "$.exchanges[0].reply.outcome" == "answered"
jsonpath "$.exchanges[0].reply.result.kind" == "sales"
jsonpath "$.exchanges[0].reply.result.rows" count == 6
jsonpath "$.exchanges[1].reply.outcome" == "refused_no_data"
# T-220: 過去の会話は、同じ時間と、質問した日時を返す
jsonpath "$.exchanges[0].reply.elapsed_ms" == {{elapsed}}
jsonpath "$.exchanges[0].asked_at" startsWith "20"
jsonpath "$.exchanges[1].asked_at" startsWith "20"

# T-106: ほかの人の会話は、一覧に出ず、番号を指定しても開けない
GET {{base_url}}/conversations
Authorization: Bearer {{other}}
HTTP 200
[Asserts]
body not contains "{{conversation}}"

GET {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{other}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

GET {{base_url}}/conversations/abc
Authorization: Bearer {{token}}
HTTP 400

# T-368: ほかの人は削除できない。本人が削除すると、一覧から消え、開けない
DELETE {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{other}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

DELETE {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 204

GET {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 404

GET {{base_url}}/conversations
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
body not contains "{{conversation}}"

DELETE {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 404

DELETE {{base_url}}/conversations/abc
Authorization: Bearer {{token}}
HTTP 400
