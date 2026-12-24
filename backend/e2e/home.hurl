# T-503: 追っている指標の API（C-18。docs/adr/0068-home-briefing.md）。覚えることは go test（T-502）で確かめる。
# 画面の E2E が同じ人で初めの 4 つを見るので、最後に初めの 4 つへ戻す。

GET {{base_url}}/me/home-metrics
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthorized"

PUT {{base_url}}/me/home-metrics
{
  "metrics": ["sales"]
}
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthorized"

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{manager_email}}",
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

PUT {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
{
  "metrics": ["repeat", "sales"]
}
HTTP 204

GET {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.metrics" count == 2
jsonpath "$.metrics[0]" == "repeat"
jsonpath "$.metrics[1]" == "sales"

# 0 個・5 個・知らない名前・重複は 400 で、覚えている並びは変わらない
PUT {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
{
  "metrics": []
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

PUT {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
{
  "metrics": ["sales", "customers", "spend", "risk", "repeat"]
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

PUT {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
{
  "metrics": ["sales", "profit"]
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

PUT {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
{
  "metrics": ["sales", "sales"]
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

PUT {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
{
  "other": ["sales"]
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.metrics" count == 2
jsonpath "$.metrics[0]" == "repeat"

PUT {{base_url}}/me/home-metrics
Authorization: Bearer {{token}}
{
  "metrics": ["sales", "customers", "spend", "risk"]
}
HTTP 204
