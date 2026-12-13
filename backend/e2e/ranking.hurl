# D-10 ランキング。データは fixture.sql。11 月の商品ごとの合計は、牛乳 2,400・緑茶 300。

GET {{base_url}}/sales/ranking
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

GET {{base_url}}/sales/ranking?n=1
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "ranking"
jsonpath "$.period.from" == "2026-11-01"
jsonpath "$.period.to" == "2026-11-30"
jsonpath "$.top" count == 1
jsonpath "$.top[0].product_name" == "牛乳 1L"
jsonpath "$.top[0].sales_amount" == 2400
jsonpath "$.bottom" count == 1
jsonpath "$.bottom[0].product_name" == "緑茶 500ml"
jsonpath "$.bottom[0].sales_amount" == 300

# n を省くと 10 件まで（商品は 2 つ）
GET {{base_url}}/sales/ranking
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.top" count == 2

# T-60: 件数が 0 以下か、上限を超えると 400。上限ちょうどは通る
GET {{base_url}}/sales/ranking?n=0
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/sales/ranking?n=-1
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales/ranking?n=51
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales/ranking?n=abc
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales/ranking?n=50
Authorization: Bearer {{token}}
HTTP 200
