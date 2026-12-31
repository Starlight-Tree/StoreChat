# N-15 ガイドの回数の上限（ADR-0028）。専用のユーザー（guide_limit_email）には、E2E の上限（1000 回）の分の記録を、前もって入れてある。
# AI は呼ばない。

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{guide_limit_email}}",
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

# T-176: 上限を超えたガイドは、200 で上限の断り。結果は付かない
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["store"],
  "period": "this_month"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_limit"
jsonpath "$.message" == "「選んで質問する」を今日使える回数を、使い切りました。明日また使えます。"
jsonpath "$.result" not exists

# 会話にも残らない
GET {{base_url}}/conversations
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.conversations" count == 0
