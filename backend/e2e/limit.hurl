# D-06 利用上限。専用のユーザー（limit_email）で、1 日の回数（100 回）を使い切る。

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{limit_email}}",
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

# 100 回までは通る
POST {{base_url}}/chat
Authorization: Bearer {{token}}
[Options]
repeat: 100
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"

# T-47（Q-20）: 101 回目は、上限の断り
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_limit"
jsonpath "$.message" contains "上限"
jsonpath "$.result" not exists
