# T-91: 同じメールアドレスで 1 分に 10 回失敗すると 429。ほかのテストに影響しないメールアドレスを使う

POST {{base_url}}/login
[Options]
repeat: 10
{
  "email": "bruteforce@example.com",
  "password": "wrong-password"
}
HTTP 401

POST {{base_url}}/login
{
  "email": "bruteforce@example.com",
  "password": "wrong-password"
}
HTTP 429
[Asserts]
jsonpath "$.code" == "too_many_requests"
jsonpath "$.message" isString
