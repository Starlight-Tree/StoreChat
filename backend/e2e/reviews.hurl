# 調べた質問の採用（docs/adr/0075-adopted-queries.md）。採用できる人は email（scripts/e2e.sh の EXPLORATION_REVIEWERS）。
# limit_email は、ほかの本部の人。manager_email は、新宿店の店長。Claude と調べる AI は、e2e/fakeai の決まった返事。

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
reviewer_id: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{reviewer_id}}"
}
HTTP 200
[Captures]
reviewer: jsonpath "$.token"
[Asserts]
jsonpath "$.can_review" == true

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{limit_email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
other_id: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{other_id}}"
}
HTTP 200
[Captures]
other: jsonpath "$.token"
[Asserts]
jsonpath "$.can_review" == false

POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{manager_email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
manager_id: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{manager_id}}"
}
HTTP 200
[Captures]
manager: jsonpath "$.token"
[Asserts]
jsonpath "$.can_review" == false

# T-598: 調べた答えは、まだ見ていない質問として、一覧の先頭に出る
POST {{base_url}}/chat
Authorization: Bearer {{reviewer}}
{
  "question": "カテゴリごとの、今月の欠品率は？（Hurl）"
}
HTTP 200
[Captures]
first_conversation: jsonpath "$.conversation_id"
first: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.can_explore" == true

POST {{base_url}}/chat/explore
Authorization: Bearer {{reviewer}}
{
  "conversation_id": "{{first_conversation}}",
  "answer_id": {{first}}
}
HTTP 200
[Asserts]
jsonpath "$.message" == "確かめていない答えです。用意した集計に無いので、AI が SQL を書いて調べました。"
jsonpath "$.result.verified_question" not exists

GET {{base_url}}/explorations
Authorization: Bearer {{reviewer}}
HTTP 200
[Asserts]
jsonpath "$.explorations[0].answer_id" == {{first}}
jsonpath "$.explorations[0].question" == "カテゴリごとの、今月の欠品率は？（Hurl）"
jsonpath "$.explorations[0].review" == "pending"
jsonpath "$.explorations[0].blocked_reason" not exists
jsonpath "$.explorations[0].result.kind" == "exploration"
jsonpath "$.explorations[0].result.sql" contains "'2026-11-01'"
# 聞いた人は返さない
body not contains "@example.com"

# T-592: ほかの本部と店長は 403、ログインなしは 401
GET {{base_url}}/explorations
Authorization: Bearer {{other}}
HTTP 403
[Asserts]
jsonpath "$.code" == "forbidden"

GET {{base_url}}/explorations
Authorization: Bearer {{manager}}
HTTP 403

GET {{base_url}}/explorations
HTTP 401

PUT {{base_url}}/explorations/{{first}}/review
Authorization: Bearer {{other}}
{
  "review": "adopted"
}
HTTP 403

PUT {{base_url}}/explorations/{{first}}/review
Authorization: Bearer {{manager}}
{
  "review": "adopted"
}
HTTP 403

# T-598: 採用すると、同じ質問が確かめ済みになる
PUT {{base_url}}/explorations/{{first}}/review
Authorization: Bearer {{reviewer}}
{
  "review": "adopted"
}
HTTP 204

POST {{base_url}}/chat
Authorization: Bearer {{reviewer}}
{
  "question": "カテゴリごとの、今月の欠品率は？（Hurl）"
}
HTTP 200
[Captures]
second_conversation: jsonpath "$.conversation_id"
second: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.can_explore" == true

POST {{base_url}}/chat/explore
Authorization: Bearer {{reviewer}}
{
  "conversation_id": "{{second_conversation}}",
  "answer_id": {{second}}
}
HTTP 200
[Asserts]
jsonpath "$.message" == "人が確かめた SQL で調べました。"
jsonpath "$.result.verified_question" == "カテゴリごとの、今月の欠品率は？（Hurl）"
jsonpath "$.result.sql" contains "BETWEEN DATE '2026-11-01' AND DATE '2026-11-30'"
jsonpath "$.result.rows" count == 2

# T-597: 「どう計算した？」は、人が確かめた SQL で調べたことを答える
POST {{base_url}}/chat
Authorization: Bearer {{reviewer}}
{
  "question": "どう計算した？",
  "conversation_id": "{{second_conversation}}"
}
HTTP 200
[Asserts]
jsonpath "$.result.conditions[0].value" contains "人が確かめた SQL"
jsonpath "$.result.conditions[1].value" == "カテゴリごとの、今月の欠品率は？（Hurl）"

# 確かめ済みの答えは、一覧に出ない。採用した質問は、採用したものとして残る
GET {{base_url}}/explorations
Authorization: Bearer {{reviewer}}
HTTP 200
[Asserts]
jsonpath "$.explorations[?(@.answer_id == {{second}})]" not exists
jsonpath "$.explorations[?(@.answer_id == {{first}})].review" == "adopted"

# T-598: 取り消すと、確かめていない答えに戻る
PUT {{base_url}}/explorations/{{first}}/review
Authorization: Bearer {{reviewer}}
{
  "review": "pending"
}
HTTP 204

POST {{base_url}}/chat
Authorization: Bearer {{reviewer}}
{
  "question": "カテゴリごとの、今月の欠品率は？（Hurl）"
}
HTTP 200
[Captures]
third_conversation: jsonpath "$.conversation_id"
third: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.can_explore" == true

POST {{base_url}}/chat/explore
Authorization: Bearer {{reviewer}}
{
  "conversation_id": "{{third_conversation}}",
  "answer_id": {{third}}
}
HTTP 200
[Asserts]
jsonpath "$.result.verified_question" not exists

# 使わない質問は、見本にならない
PUT {{base_url}}/explorations/{{first}}/review
Authorization: Bearer {{reviewer}}
{
  "review": "rejected"
}
HTTP 204

GET {{base_url}}/explorations
Authorization: Bearer {{reviewer}}
HTTP 200
[Asserts]
jsonpath "$.explorations[?(@.answer_id == {{first}})].review" == "rejected"

# T-598: 期間を入れ替えられない SQL は 409 と理由、ない番号は 404、知らない値は 400
POST {{base_url}}/chat
Authorization: Bearer {{reviewer}}
{
  "question": "2025 年と 2026 年の、売上の合計を比べて"
}
HTTP 200
[Captures]
years_conversation: jsonpath "$.conversation_id"
years: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.can_explore" == true

POST {{base_url}}/chat/explore
Authorization: Bearer {{reviewer}}
{
  "conversation_id": "{{years_conversation}}",
  "answer_id": {{years}}
}
HTTP 200

GET {{base_url}}/explorations
Authorization: Bearer {{reviewer}}
HTTP 200
[Asserts]
jsonpath "$.explorations[0].blocked_reason" == "行ごとに期間が違うので、採用できません。"

PUT {{base_url}}/explorations/{{years}}/review
Authorization: Bearer {{reviewer}}
{
  "review": "adopted"
}
HTTP 409
[Asserts]
jsonpath "$.code" == "conflict"
jsonpath "$.message" == "行ごとに期間が違うので、採用できません。"

PUT {{base_url}}/explorations/999999999/review
Authorization: Bearer {{reviewer}}
{
  "review": "adopted"
}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

PUT {{base_url}}/explorations/{{first}}/review
Authorization: Bearer {{reviewer}}
{
  "review": "maybe"
}
HTTP 400
