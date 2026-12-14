# C-15 C-12: ガイドの質問と答えの組（steps）が、会話に残り、過去の会話で返る（ADR-0019）。データは fixture.sql。
# AI は呼ばない。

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

# T-146: 付けた質問と答えが、出した順に残る
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "sales",
  "group_by": ["store"],
  "period": "this_month",
  "steps": [
    {"prompt": "何の数字を見ますか？", "answer": "売上", "answered_at": "2026-12-14T00:00:00Z"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "もう 1 つ分けますか？", "answer": "分けない"},
    {"prompt": "いつの数字ですか？", "answer": "今月"},
    {"prompt": "ほかの月と比べますか？", "answer": "比べない"}
  ]
}
HTTP 200
[Captures]
conversation: jsonpath "$.conversation_id"
[Asserts]
jsonpath "$.result.kind" == "sales"
# T-220: ガイドの返事にも、かかった時間が付く
jsonpath "$.elapsed_ms" >= 0

# 次の候補から出した結果のように、steps がないものには、steps が付かない
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "topic": "ranking",
  "period": "this_month",
  "n": 5
}
HTTP 200

GET {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.exchanges" count == 2
jsonpath "$.exchanges[0].question" == "売上を、店舗別に見る（今月）"
jsonpath "$.exchanges[0].steps" count == 5
jsonpath "$.exchanges[0].steps[0].prompt" == "何の数字を見ますか？"
jsonpath "$.exchanges[0].steps[0].answer" == "売上"
jsonpath "$.exchanges[0].steps[1].prompt" == "どう分けて見ますか？"
jsonpath "$.exchanges[0].steps[1].answer" == "店舗別"
jsonpath "$.exchanges[0].steps[4].answer" == "比べない"
# T-220: 選んだ日時も返る。付けていない組には付かない
jsonpath "$.exchanges[0].asked_at" startsWith "20"
jsonpath "$.exchanges[0].steps[0].answered_at" startsWith "2026-12-14T00:00:00"
jsonpath "$.exchanges[0].steps[1].answered_at" not exists
jsonpath "$.exchanges[1].steps" not exists

# 文章の質問には、steps が付かない
POST {{base_url}}/chat
Authorization: Bearer {{token}}
{
  "conversation_id": "{{conversation}}",
  "question": "どう計算した？"
}
HTTP 200

GET {{base_url}}/conversations/{{conversation}}
Authorization: Bearer {{token}}
HTTP 200
[Asserts]
jsonpath "$.exchanges" count == 3
jsonpath "$.exchanges[2].steps" not exists

# 30 組と、100 字は、通る（字数は、バイトでなく文字で数える）
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast_accuracy",
  "steps": [
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "ああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああ", "answer": "ああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああ"}
  ]
}
HTTP 200

# 31 組以上は 400
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast_accuracy",
  "steps": [
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"},
    {"prompt": "どう分けて見ますか？", "answer": "店舗別"}
  ]
}
HTTP 400

# 101 字以上は 400（質問・答えのどちらも）
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast_accuracy",
  "steps": [{"prompt": "あああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああ", "answer": "店舗別"}]
}
HTTP 400

POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast_accuracy",
  "steps": [{"prompt": "どう分けて見ますか？", "answer": "あああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああああ"}]
}
HTTP 400

# 空の文は 400
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "topic": "forecast_accuracy",
  "steps": [{"prompt": "どう分けて見ますか？", "answer": ""}]
}
HTTP 400
