# T-615: 覚えている設定の API（C-20。docs/adr/0077-remembered-answers.md）。いつ覚えるか・どう使うかは go test（T-603〜T-612）で確かめる。
# AI は e2e/fakeai の決まった返事。データは fixture.sql（最終日 2026-11-30）。
# ほかのテストの聞き返しを変えないように、ここだけの Google アカウントを使う。

# トークンがなければ 401
GET {{base_url}}/me/preferences
HTTP 401

DELETE {{base_url}}/me/preferences
HTTP 401

DELETE {{base_url}}/me/preferences/1
HTTP 401

PUT {{base_url}}/me/preferences/compare
{
  "compare": "none"
}
HTTP 401

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=any
{
  "postBody": "id_token=%7B%22sub%22%3A%22google-preferences%22%2C%22email%22%3A%22preferences%40example.com%22%2C%22email_verified%22%3Atrue%7D&providerId=google.com",
  "requestUri": "http://localhost",
  "returnSecureToken": true,
  "returnIdpCredential": true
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

# 初めは、何も覚えていない
GET {{base_url}}/me/preferences
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.answers" count == 0
jsonpath "$.compare" == "none"

# 聞き返しに文章で答えると、覚える
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "先月の売上は？"
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
[Asserts]
jsonpath "$.outcome" == "clarify"
jsonpath "$.preferences" not exists

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "先月の店舗別で",
  "conversation_id": "{{conversation}}"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.preferences" count == 1
jsonpath "$.preferences[0].status" == "remembered"
jsonpath "$.preferences[0].kind" == "dimension"
jsonpath "$.preferences[0].text" == "売上は、店舗別"

# 次は、聞き返さずに答える
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "先月の売上は？"
}
HTTP 200
[Captures]
used_id: jsonpath "$.preferences[0].preference_id"
[Asserts]
jsonpath "$.outcome" == "answered"
jsonpath "$.result.group_by[0]" == "store"
jsonpath "$.result.period.from" == "2026-10-01"
jsonpath "$.preferences[0].status" == "used"

# 一覧に出る
GET {{base_url}}/me/preferences
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.answers" count == 1
jsonpath "$.answers[0].preference_id" == {{used_id}}
jsonpath "$.answers[0].kind" == "dimension"
jsonpath "$.answers[0].asked" == "売上を、何ごとに見るか"
jsonpath "$.answers[0].answer" == "店舗別"
jsonpath "$.answers[0].remembered_at" isIsoDate

# 1 つ消すと、また聞き返す。もう一度消すと 404
DELETE {{base_url}}/me/preferences/{{used_id}}
Authorization: Bearer {{token}}
HTTP 204

DELETE {{base_url}}/me/preferences/{{used_id}}
Authorization: Bearer {{token}}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

DELETE {{base_url}}/me/preferences/abc
Authorization: Bearer {{token}}
HTTP 400

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "先月の売上は？"
}
HTTP 200
[Asserts]
jsonpath "$.outcome" == "clarify"

# 比べ方を選ぶと、ひと月の売上に付く
PUT {{base_url}}/me/preferences/compare
Authorization: Bearer {{token}}
{
  "compare": "previous_month"
}
HTTP 204

PUT {{base_url}}/me/preferences/compare
Authorization: Bearer {{token}}
{
  "compare": "previous_week"
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "question": "先月の店舗別で"
}
HTTP 200
[Asserts]
jsonpath "$.result.compare" == "previous_month"
jsonpath "$.preferences" count == 1
jsonpath "$.preferences[0].kind" == "compare"
jsonpath "$.preferences[0].status" == "used"
jsonpath "$.preferences[0].text" == "ひと月の売上は、前の月と比べる"

# 商品の候補を選んだときの印は、言葉と 1 つの商品があるときだけ使える。覚えると、一覧に出る
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_3_months",
  "product_ids": [101],
  "remember": true
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["month"],
  "period": "last_3_months",
  "product_ids": [101],
  "product_word": "牛乳",
  "remember": true
}
HTTP 200
[Asserts]
jsonpath "$.preferences[0].status" == "remembered"
jsonpath "$.preferences[0].text" == "「牛乳」は、牛乳 1L"

# 全部消しても、比べ方は残る
DELETE {{base_url}}/me/preferences
Authorization: Bearer {{token}}
HTTP 204

GET {{base_url}}/me/preferences
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.answers" count == 0
jsonpath "$.compare" == "previous_month"

PUT {{base_url}}/me/preferences/compare
Authorization: Bearer {{token}}
{
  "compare": "none"
}
HTTP 204

GET {{base_url}}/me/preferences
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.compare" == "none"
