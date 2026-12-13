# D-05 予測 API。データは fixture.sql（牛乳 1L = 101 の予測が 28 日分）。

GET {{base_url}}/forecasts?product_id=101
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

# T-72: 28 日分の予測と、直近 28 日の実績
GET {{base_url}}/forecasts?product_id=101
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "forecast"
jsonpath "$.product.product_name" == "牛乳 1L"
jsonpath "$.store" not exists
jsonpath "$.method" == "lightgbm"
jsonpath "$.trained_until" == "2026-11-30"
jsonpath "$.horizon_days" == 28
jsonpath "$.actuals" count == 28
jsonpath "$.actuals[27].date" == "2026-11-30"
jsonpath "$.actuals[27].units" == 12
jsonpath "$.forecasts" count == 28
jsonpath "$.forecasts[0].date" == "2026-12-01"
jsonpath "$.forecasts[0].predicted_units" == 6
jsonpath "$.accuracy.score" == 0.8
jsonpath "$.accuracy.baseline_score" == 1
jsonpath "$.accuracy.period.from" == "2026-11-03"

GET {{base_url}}/forecasts?product_id=101&store_id=2
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.store.store_name" == "渋谷店"
jsonpath "$.forecasts[0].predicted_units" == 4

# T-73: 1 日と 28 日は通り、0 日と 29 日は 400
GET {{base_url}}/forecasts?product_id=101&horizon_days=1
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.forecasts" count == 1

GET {{base_url}}/forecasts?product_id=101&horizon_days=28
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.forecasts" count == 28

GET {{base_url}}/forecasts?product_id=101&horizon_days=0
Authorization: Bearer {{token}}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

GET {{base_url}}/forecasts?product_id=101&horizon_days=29
Authorization: Bearer {{token}}
HTTP 400

GET {{base_url}}/forecasts
Authorization: Bearer {{token}}
HTTP 400

# T-74: 商品や店舗が見つからないと 404。予測がまだない商品も同じ
GET {{base_url}}/forecasts?product_id=999
Authorization: Bearer {{token}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

GET {{base_url}}/forecasts?product_id=101&store_id=99
Authorization: Bearer {{token}}
HTTP 404

GET {{base_url}}/forecasts?product_id=102
Authorization: Bearer {{token}}
HTTP 404

# 全商品の当たり具合
GET {{base_url}}/forecasts/accuracy
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.kind" == "forecast_accuracy"
jsonpath "$.accuracy.score" == 0.8
jsonpath "$.products" == 1
jsonpath "$.better_products" == 1
