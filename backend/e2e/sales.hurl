# D-02 集計 API。データは fixture.sql。

# T-15: トークンがない・正しくないと 401
GET {{base_url}}/sales?group_by=month,store
HTTP 401
[Asserts]
jsonpath "$.code" == "unauthorized"

GET {{base_url}}/sales?group_by=month,store
Authorization: Bearer not-a-token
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

# T-14: 月別の店舗売上が、既知のデータどおりに返る
GET {{base_url}}/sales?group_by=month,store
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.rows" count == 6
jsonpath "$.rows[0].month" == "2026-09"
jsonpath "$.rows[0].store_id" == 1
jsonpath "$.rows[0].store_name" == "新宿店"
jsonpath "$.rows[0].sales_amount" == 2600
jsonpath "$.rows[1].sales_amount" == 1000
jsonpath "$.rows[2].sales_amount" == 1400
jsonpath "$.rows[3].sales_amount" == 1200
jsonpath "$.rows[4].sales_amount" == 900
jsonpath "$.rows[5].store_name" == "渋谷店"
jsonpath "$.rows[5].sales_amount" == 1800
# T-16: 期間・指標・切り口が入っている
jsonpath "$.kind" == "sales"
jsonpath "$.metric" == "sales_amount"
jsonpath "$.group_by" count == 2
jsonpath "$.group_by[0]" == "month"
jsonpath "$.group_by[1]" == "store"
jsonpath "$.period.from" == "2026-09-01"
jsonpath "$.period.to" == "2026-11-30"

# 期間と切り口を指定する。選んでいない切り口の項目は入らない
GET {{base_url}}/sales?group_by=store&from=2026-09-01&to=2026-09-30
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.rows" count == 2
jsonpath "$.rows[0].sales_amount" == 2600
jsonpath "$.rows[0].month" not exists
jsonpath "$.period.to" == "2026-09-30"

# データがない期間は、空の一覧
GET {{base_url}}/sales?group_by=month&from=2020-01-01&to=2020-12-31
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.rows" count == 0

# T-17: 一覧にない切り口は 400
GET {{base_url}}/sales?group_by=age
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/sales?group_by=month,month
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

# D-03: 商品の切り口
GET {{base_url}}/sales?group_by=product&from=2026-11-01&to=2026-11-30
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.rows" count == 2
jsonpath "$.rows[0].product_id" == 101
jsonpath "$.rows[0].product_name" == "牛乳 1L"
jsonpath "$.rows[0].sales_amount" == 2400
jsonpath "$.rows[1].sales_amount" == 300

# T-56: 時間帯と商品は、組み合わせられないので 400
GET {{base_url}}/sales?group_by=hour,product
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

# T-18: 期間の片方だけ、または順番が逆だと 400
GET {{base_url}}/sales?group_by=month&from=2026-09-01
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/sales?group_by=month&to=2026-09-30
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales?group_by=month&from=2026-10-01&to=2026-09-01
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/sales?group_by=month&from=yesterday&to=2026-09-30
Authorization: Bearer {{token}}
HTTP 400
