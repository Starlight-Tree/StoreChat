# D-01 認証 API。email と password は scripts/e2e.sh が渡す。

# T-05: 正しいメールアドレスとパスワードで、200 とトークン
POST {{base_url}}/login
{
  "email": "{{email}}",
  "password": "{{password}}"
}
HTTP 200
[Asserts]
jsonpath "$.token" isString
jsonpath "$.expires_at" isString

# T-06: パスワードが違うと 401
POST {{base_url}}/login
{
  "email": "{{email}}",
  "password": "wrong-password"
}
HTTP 401
[Asserts]
jsonpath "$.code" == "invalid_credentials"
jsonpath "$.message" == "メールアドレスかパスワードが違います。"
jsonpath "$.token" not exists

# T-07: 登録のないメールアドレスでも、同じ 401
POST {{base_url}}/login
{
  "email": "nobody@example.com",
  "password": "{{password}}"
}
HTTP 401
[Asserts]
jsonpath "$.code" == "invalid_credentials"
jsonpath "$.message" == "メールアドレスかパスワードが違います。"

# T-08: メールアドレスかパスワードがないと 400
POST {{base_url}}/login
{
  "email": "{{email}}"
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

POST {{base_url}}/login
{
  "password": "{{password}}"
}
HTTP 400
[Asserts]
jsonpath "$.code" == "invalid_request"

POST {{base_url}}/login
{
  "email": "",
  "password": ""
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
