# D-21 A3 のレポートの API（ADR-0059）。データは fixture.sql（最終日 2026-11-30）。AI は呼ばない。
# ガイドで答えを 1 つ会話に残し、その答えから紙の部品と PDF を作る。

# T-434: ログインなしは 401
POST {{base_url}}/reports/a3
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer": 1
}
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

# T-434: 形の誤った本文は 400（答えの番号が 0、会話の番号がない、対策の欄が 200 字を超える）
POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer": 0
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "answer": 1
}
HTTP 400

POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer": 1,
  "measures": {
    "action": "あいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあいうえおかきくけこあ"
  }
}
HTTP 400

# まだ答えのない会話は 404
POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer": 1
}
HTTP 404
[Asserts]
jsonpath "$.code" == "not_found"

# ガイドで、11 月の店舗別の売上を、会話に残す
POST {{base_url}}/guide
Authorization: Bearer {{token}}
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "topic": "sales",
  "group_by": ["store"],
  "period": "this_month"
}
HTTP 200
[Captures]
answer_id: jsonpath "$.answer_id"
[Asserts]
jsonpath "$.outcome" == "answered"

# T-528 の通し: 返事の answer_id で、その答えの紙が作れる
POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer_id": {{answer_id}}
}
HTTP 200
[Asserts]
jsonpath "$.summary" contains "2,700 円"

# 紙の部品。11 月の売上は 新宿店 900・渋谷店 1,800
POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer": 1,
  "measures": {"action": "渋谷店の夕方の品出しを増やす"}
}
HTTP 200
[Asserts]
header "Content-Type" contains "application/json"
jsonpath "$.title" contains "売上を"
jsonpath "$.summary" contains "2,700 円"
jsonpath "$.table.rows[0][0]" == "新宿店"
jsonpath "$.table.rows[0][1]" == "900"
jsonpath "$.measures.action" == "渋谷店の夕方の品出しを増やす"
jsonpath "$.note" == "データはすべて架空のサンプルです。"

# T-433 の通し: PDF
POST {{base_url}}/reports/a3
Authorization: Bearer {{token}}
Accept: application/pdf
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer": 1
}
HTTP 200
[Asserts]
header "Content-Type" == "application/pdf"
header "Cache-Control" == "no-store"
header "Content-Disposition" startsWith "attachment;"
bytes startsWith hex,255044462d;

# ほかの人（店長）は、この会話の答えを読めない（404）
POST {{auth_emulator_url}}/identitytoolkit.googleapis.com/v1/accounts:signInWithPassword?key=any
{
  "email": "{{manager_email}}",
  "password": "{{password}}",
  "returnSecureToken": true
}
HTTP 200
[Captures]
manager_id_token: jsonpath "$.idToken"

POST {{base_url}}/login
{
  "id_token": "{{manager_id_token}}"
}
HTTP 200
[Captures]
manager_token: jsonpath "$.token"

POST {{base_url}}/reports/a3
Authorization: Bearer {{manager_token}}
{
  "conversation_id": "9b1e6c2a-4d7f-4e3a-8c5b-0a2f6d9e1c47",
  "answer": 1
}
HTTP 404
