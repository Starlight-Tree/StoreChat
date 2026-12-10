# T-93: 監視が呼ぶ。トークンは要らない
GET {{base_url}}/health
HTTP 200
[Asserts]
jsonpath "$.status" == "ok"
