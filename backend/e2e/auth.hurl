# D-01 認証 API。T-05〜T-07（メールアドレスとパスワードの直接の検査）は、ADR-0029 で Identity Platform のログインに
# 置き換え、go test（T-177〜T-180）へ移した。ここに残すのは、本文の検査だけ。

# T-08: id_token がないと 400
POST {{base_url}}/login
{}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

POST {{base_url}}/login
{
  "id_token": ""
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

# JSON として読めない本文も 400
POST {{base_url}}/login
Content-Type: application/json
```
not json
```
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

# T-384: ログインなしで表示名を変えようとすると 401。メール・パスワードのアカウントは 403 で、名前は変わらない
PUT {{base_url}}/me/display-name
{
  "display_name": "書き換え"
}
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
shown_name: jsonpath "$.display_name"

PUT {{base_url}}/me/display-name
Authorization: Bearer {{token}}
{
  "display_name": "書き換え"
}
HTTP 403
[Asserts]
jsonpath "$.code" == "forbidden"

POST {{base_url}}/login
{
  "id_token": "{{id_token}}"
}
HTTP 200
[Asserts]
jsonpath "$.display_name" == "{{shown_name}}"
