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
