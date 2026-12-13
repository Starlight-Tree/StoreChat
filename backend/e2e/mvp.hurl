# MVP の流れ: ログインして、得たトークンで、月別の店舗売上を取る。
# データは fixture.sql。email と password は scripts/e2e.sh が渡す。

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
[Asserts]
jsonpath "$.token" isString
jsonpath "$.expires_at" isString

GET {{base_url}}/sales?group_by=month,store
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "sales"
jsonpath "$.metric" == "sales_amount"
jsonpath "$.period.from" == "2026-09-01"
jsonpath "$.period.to" == "2026-11-30"
jsonpath "$.rows" count == 6
jsonpath "$.rows[0].month" == "2026-09"
jsonpath "$.rows[0].store_name" == "新宿店"
jsonpath "$.rows[0].sales_amount" == 2600
jsonpath "$.rows[1].store_name" == "渋谷店"
jsonpath "$.rows[1].sales_amount" == 1000
jsonpath "$.rows[5].month" == "2026-11"
jsonpath "$.rows[5].sales_amount" == 1800
