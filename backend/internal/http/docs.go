package http

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/http/api"
)

// docsPage は、API 仕様の試し打ちのページ（docs/adr/0022-api-docs-try-it.md）。
// Scalar は、版を固定し、中身が変わったら読み込まない（SRI）。呼ぶ先は、ページを開いた場所（API 自身）。
// 開発者向けの帯、Scalar の AI に聞く機能、利用状況の送信は切る。トークンはブラウザに保存しない（既定のまま）。
const docsPage = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>StoreChat API 仕様</title>
<link rel="icon" href="data:,">
</head>
<body>
<div id="app"></div>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.88.0/dist/browser/standalone.js"
  integrity="sha384-EqxZbpc6fWzLoOtNJjm24j61zNQ6Rx5036TDFn84mI+ScgpUOYBghjuYMGddOviy"
  crossorigin="anonymous"></script>
<script>
  Scalar.createApiReference('#app', {
    url: '/openapi.json',
    servers: [{ url: window.location.origin }],
    showDeveloperTools: 'never',
    agent: { disabled: true },
    telemetry: false,
  })
</script>
</body>
</html>
`

// registerDocs は、GET /docs（ページ）と GET /openapi.json（仕様）を足す。どちらもログインは要らない。
// 仕様は、型を作るときに埋め込んだ openapi.yaml。API の機能ではないので、openapi.yaml には載せない。
func registerDocs(router *gin.Engine) {
	swagger, err := api.GetSwagger()
	if err != nil {
		panic(err)
	}
	spec, err := swagger.MarshalJSON()
	if err != nil {
		panic(err)
	}
	router.GET("/docs", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(docsPage))
	})
	router.GET("/openapi.json", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", spec)
	})
}
