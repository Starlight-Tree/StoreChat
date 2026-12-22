# T-406: 欠品の見込みの API（D-19。docs/adr/0052-stock-outlook.md）。計算は go test で確かめる。
# データは fixture.sql（在庫がないので、出せない＝404）。

GET {{base_url}}/inventory/outlook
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

GET {{base_url}}/inventory/outlook?store_id=abc
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/inventory/outlook
Authorization: Bearer {{token}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"
jsonpath "$.message" == "欠品の見込みを出せません。在庫と予測が、まだそろっていません。"
