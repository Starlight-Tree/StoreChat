# T-41: 曖昧な質問には、聞き返す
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
  "question": "売上を見せて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "clarify"
jsonpath "$.message" isString
jsonpath "$.result" not exists
