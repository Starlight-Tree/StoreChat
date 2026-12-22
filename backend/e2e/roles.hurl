# D-11 ロール別の見える範囲。manager_email は、新宿店の店長。データは fixture.sql。
# 9〜11 月の売上の合計は、新宿店 4,900・渋谷店 4,000。

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{manager_email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
manager_idt: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{manager_idt}}"
}
HTTP 200
[Captures]
manager: jsonpath "$.token"

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
headquarters_idt: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{headquarters_idt}}"
}
HTTP 200
[Captures]
headquarters: jsonpath "$.token"

# T-90: 店長には自店舗だけ
GET {{base_url}}/sales?group_by=store
Authorization: Bearer {{manager}}
HTTP 200
[Asserts]
jsonpath "$.rows" count == 1
jsonpath "$.rows[0].store_name" == "新宿店"
jsonpath "$.rows[0].sales_amount" == 4900

# 本部には全店舗
GET {{base_url}}/sales?group_by=store
Authorization: Bearer {{headquarters}}
HTTP 200
[Asserts]
jsonpath "$.rows" count == 2
jsonpath "$.rows[0].sales_amount" == 4900
jsonpath "$.rows[1].sales_amount" == 4000

# 切り口に店舗がなくても、合計は自店舗の分だけ
GET {{base_url}}/sales?group_by=region
Authorization: Bearer {{manager}}
HTTP 200
[Asserts]
jsonpath "$.rows[0].sales_amount" == 4900

# 11 月の牛乳は、新宿店 600・渋谷店 1,800
GET {{base_url}}/sales/ranking
Authorization: Bearer {{manager}}
HTTP 200
[Asserts]
jsonpath "$.top[0].sales_amount" == 600

GET {{base_url}}/sales/ranking
Authorization: Bearer {{headquarters}}
HTTP 200
[Asserts]
jsonpath "$.top[0].sales_amount" == 2400

# 予測は、店舗を省いても自店舗になる（本部は全店舗の合計）
GET {{base_url}}/forecasts?product_id=101
Authorization: Bearer {{manager}}
HTTP 200
[Asserts]
jsonpath "$.store.store_name" == "新宿店"
jsonpath "$.forecasts[0].predicted_units" == 2

GET {{base_url}}/forecasts?product_id=101
Authorization: Bearer {{headquarters}}
HTTP 200
[Asserts]
jsonpath "$.store" not exists
jsonpath "$.forecasts[0].predicted_units" == 6

# 範囲の外は 403
GET {{base_url}}/forecasts?product_id=101&store_id=2
Authorization: Bearer {{manager}}
HTTP 403
[Asserts]
jsonpath "$.code" == "forbidden"

GET {{base_url}}/customers/repeat
Authorization: Bearer {{manager}}
HTTP 403
[Asserts]
jsonpath "$.code" == "forbidden"

GET {{base_url}}/customers/repeat
Authorization: Bearer {{headquarters}}
HTTP 200

# チャットも同じ範囲になり、どの店舗の結果かが付く
POST {{base_url}}/chat
Authorization: Bearer {{manager}}
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
[Asserts]
jsonpath "$.result.rows" count == 3
jsonpath "$.store_scope.store_name" == "新宿店"

POST {{base_url}}/chat
Authorization: Bearer {{manager}}
{
  "question": "どう計算した？",
  "conversation_id": "{{conversation}}"
}
HTTP 200
[Asserts]
jsonpath "$.result.conditions[3].label" == "店舗"
jsonpath "$.result.conditions[3].value" == "新宿店だけ"

POST {{base_url}}/chat
Authorization: Bearer {{headquarters}}
{
  "question": "月別の店舗売上を見せて"
}
HTTP 200
[Asserts]
jsonpath "$.result.rows" count == 6
jsonpath "$.store_scope" not exists

# 範囲の外は、理由をつけて断る
POST {{base_url}}/chat
Authorization: Bearer {{manager}}
{
  "question": "渋谷店の牛乳の、明日の予測を見せて"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_out_of_scope"
jsonpath "$.message" == "見られるのは、担当の店舗のデータだけです。"
jsonpath "$.result" not exists

POST {{base_url}}/chat
Authorization: Bearer {{manager}}
{
  "question": "リピート客の割合は、地域ごとにどう違う？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "refused_out_of_scope"
jsonpath "$.message" == "地域ごとのリピート率は、本部だけが見られます。"
jsonpath "$.result" not exists

# T-393: 本部だけの操作（D-18。docs/adr/0051-role-pages.md）。利用の合計は、本部は読め、店長は断られる
GET {{base_url}}/usage/daily
Authorization: Bearer {{headquarters}}
HTTP 200
[Asserts]
jsonpath "$.today.cost_limit_yen" exists
jsonpath "$.today.guide_limit" exists
jsonpath "$.days" count == 30
jsonpath "$.days[29].day" matches /^\d{4}-\d{2}-\d{2}$/
jsonpath "$.days[29].users" >= 0
# 人ごとの値・メールアドレス・質問の文は返さない
body not contains "@example.com"

GET {{base_url}}/usage/daily
Authorization: Bearer {{manager}}
HTTP 403
[Asserts]
jsonpath "$.code" == "forbidden"
jsonpath "$.message" == "この機能は、本部だけが使えます。"

GET {{base_url}}/usage/daily
HTTP 401

# T-394: ログインの応答に役割が入る（本部は hq、店長は manager）
POST {{base_url}}/login
{
  "id_token": "{{headquarters_idt}}"
}
HTTP 200
[Asserts]
jsonpath "$.role" == "hq"

POST {{base_url}}/login
{
  "id_token": "{{manager_idt}}"
}
HTTP 200
[Asserts]
jsonpath "$.role" == "manager"
