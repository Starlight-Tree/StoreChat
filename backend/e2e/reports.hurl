# T-97: 比較・在庫・欠品・客単価・リピート率の API。計算の正しさは go test で確かめる。
# データは fixture.sql（在庫と客のデータはないので、行は空）。

GET {{base_url}}/inventory
HTTP 401

GET {{base_url}}/customers/repeat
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

# 前月比: 渋谷店は 10 月 1,200 → 11 月 1,800
GET {{base_url}}/sales?group_by=store&compare=previous_month
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.compare" == "previous_month"
jsonpath "$.period.from" == "2026-11-01"
jsonpath "$.compare_period.from" == "2026-10-01"
jsonpath "$.compare_period.to" == "2026-10-31"
jsonpath "$.rows[1].sales_amount" == 1800
jsonpath "$.rows[1].compare_amount" == 1200
jsonpath "$.rows[1].ratio" == 1.5

# 前の年のデータはないので、比は入らない
GET {{base_url}}/sales?group_by=store&compare=previous_year
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.rows[0].compare_amount" not exists
jsonpath "$.rows[0].ratio" not exists

GET {{base_url}}/sales?group_by=month&compare=previous_month
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales?group_by=store&compare=previous_week
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/inventory
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "inventory"
jsonpath "$.month" == "2026-11"
jsonpath "$.rows" count == 0

GET {{base_url}}/inventory/stockouts?month=2026-10
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "stockouts"
jsonpath "$.month" == "2026-10"

GET {{base_url}}/customers/spend
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "spend"
jsonpath "$.month" == "2026-11"

GET {{base_url}}/customers/repeat
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "repeat"

GET {{base_url}}/inventory?month=2026-13
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/customers/spend?month=last
Authorization: Bearer {{token}}
HTTP 400
