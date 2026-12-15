# T-156: API 仕様の試し打ちのページ（/docs）と仕様（/openapi.json）は、ログインなしで開ける（docs/adr/0022-api-docs-try-it.md）
GET {{base_url}}/docs
HTTP 200
[Asserts]
header "Content-Type" contains "text/html"
body contains "/openapi.json"
body contains "@scalar/api-reference"

GET {{base_url}}/openapi.json
HTTP 200
[Asserts]
header "Content-Type" contains "application/json"
jsonpath "$.openapi" startsWith "3."
jsonpath "$.info.title" exists
jsonpath "$.paths['/chat'].post" exists

# T-231: /docs?op=<メソッド> <パス> で開くと、その操作の試し打ち（Test）だけを出す。ドキュメントサイトの「試す」が、右の欄に出す（docs/adr/0022-api-docs-try-it.md）
GET {{base_url}}/docs
[QueryStringParams]
op: GET /sales
HTTP 200
[Asserts]
header "Content-Type" contains "text/html"
body contains "get('op')"
body contains "Test Request ("
