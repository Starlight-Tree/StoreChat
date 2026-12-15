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
<style>
  /* ?op= で開いたときは、参照の本文を隠し、試し打ちの画面（dialog）だけを出す。Scalar は 1.88.0 に固定してあるので、この作りに頼ってよい */
  html.test-only #app { visibility: hidden; }
  html.test-only dialog[open] { visibility: visible; }
  html.test-only dialog::backdrop { background: transparent !important; backdrop-filter: none !important; }
  html.test-only .open-api-client-button, html.test-only .app-exit-button, html.test-only .scalar-sidebar-toggle { display: none !important; }
</style>
</head>
<body>
<div id="app"></div>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.88.0/dist/browser/standalone.js"
  integrity="sha384-EqxZbpc6fWzLoOtNJjm24j61zNQ6Rx5036TDFn84mI+ScgpUOYBghjuYMGddOviy"
  crossorigin="anonymous"></script>
<script>
  var config = {
    url: '/openapi.json',
    servers: [{ url: window.location.origin }],
    showDeveloperTools: 'never',
    agent: { disabled: true },
    telemetry: false,
  }

  // ?op=GET /sales で開いたときは、その操作の試し打ち（Test）だけを出す。ドキュメントサイトの「Try it」が、右の欄に出す。
  // 閉じられたときは、親のページへ知らせる。操作が見つからないときや、10 秒たっても開けないときは、全体のページを出す。
  function openTest(method, path) {
    var label = 'Test Request (' + method + ' ' + path + ')'
    var opened = false
    var shown = false
    var observer = new MutationObserver(function () {
      if (!opened) {
        var buttons = document.querySelectorAll('button')
        for (var i = 0; i < buttons.length; i++) {
          if (buttons[i].textContent.indexOf(label) !== -1) {
            opened = true
            buttons[i].click()
            return
          }
        }
        return
      }
      var visible = !!document.querySelector('dialog[open]')
      if (visible) shown = true
      if (shown && !visible) {
        observer.disconnect()
        parent.postMessage('storechat-test-closed', '*')
      }
    })
    observer.observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['open'] })
    setTimeout(function () {
      if (!shown) {
        observer.disconnect()
        document.documentElement.classList.remove('test-only')
      }
    }, 10000)
  }

  function start() {
    var parts = (new URLSearchParams(location.search).get('op') || '').split(' ')
    if (parts.length !== 2) return Scalar.createApiReference('#app', config)
    var method = parts[0].toLowerCase()
    var path = parts[1]
    fetch('/openapi.json')
      .then(function (r) { return r.json() })
      .then(function (spec) {
        var item = (spec.paths[path] || {})[method]
        if (!item) return Scalar.createApiReference('#app', config)
        document.documentElement.classList.add('test-only')
        if (!location.hash) location.hash = '#tag/' + item.tags[0] + '/' + method.toUpperCase() + path
        Scalar.createApiReference('#app', config)
        openTest(method, path)
      }, function () { Scalar.createApiReference('#app', config) })
  }
  start()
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
