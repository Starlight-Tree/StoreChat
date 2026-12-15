package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"storechat/internal/http/api"
)

// DocsLogin は、試し打ちが、ページを開いたときに自動でログインするための設定（docs/adr/0022-api-docs-try-it.md）。
// 値は、公開しているデモ口座と、Web 用の API キー（Google が、公開してよい値として発行する）。nil なら、ログインは手で行う。
type DocsLogin struct {
	APIKey       string `json:"apiKey"`
	Email        string `json:"email"`
	Password     string `json:"password"`
	EmulatorHost string `json:"emulatorHost,omitempty"` // 手元の Auth エミュレーター（ブラウザーから届く名前）。本番は空
}

// docsPage は、API 仕様の試し打ちのページ（docs/adr/0022-api-docs-try-it.md）。
// Scalar は、版を固定し、中身が変わったら読み込まない（SRI）。呼ぶ先は、ページを開いた場所（API 自身）。
// 開発者向けの帯、Scalar の AI に聞く機能、利用状況の送信は切る。トークンはブラウザに保存しない（既定のまま）。
// DOCS_LOGIN は、DocsLogin の JSON（無ければ null）に置き換える。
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
  /* 自動でログインできたときは、認証欄（トークンの入力）を隠す。認証欄は、見出しの帯に auth-indicator を持つ section */
  html.test-only.signed-in dialog section:has(> div > button [data-testid="auth-indicator"]) { display: none !important; }
  html.test-only .open-api-client-button, html.test-only .app-exit-button, html.test-only .scalar-sidebar-toggle { display: none !important; }
</style>
</head>
<body>
<div id="app"></div>
<script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference@1.88.0/dist/browser/standalone.js"
  integrity="sha384-EqxZbpc6fWzLoOtNJjm24j61zNQ6Rx5036TDFn84mI+ScgpUOYBghjuYMGddOviy"
  crossorigin="anonymous"></script>
<script>
  var login = DOCS_LOGIN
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

  // 設定があれば、デモ口座でログインして、API のトークンを返す（Identity Platform → POST /login）。できなければ null（手で入れる）
  function signIn() {
    if (!login) return Promise.resolve(null)
    var base = login.emulatorHost ? 'http://' + login.emulatorHost + '/identitytoolkit.googleapis.com' : 'https://identitytoolkit.googleapis.com'
    var json = function (r) { if (!r.ok) throw new Error(r.status); return r.json() }
    return fetch(base + '/v1/accounts:signInWithPassword?key=' + encodeURIComponent(login.apiKey), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: login.email, password: login.password, returnSecureToken: true }),
    }).then(json).then(function (r) {
      return fetch('/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ id_token: r.idToken }) })
    }).then(json).then(function (r) { return r.token }).catch(function () { return null })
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

  // 先にログインして、トークンを Scalar の設定に入れる。入れたときだけ、試し打ちの画面の認証欄を隠す（入れられなければ、手で入れられるように残す）
  signIn().then(function (token) {
    if (token) {
      config.authentication = { preferredSecurityScheme: 'bearerAuth', securitySchemes: { bearerAuth: { token: token } } }
      document.documentElement.classList.add('signed-in')
    }
    start()
  })
</script>
</body>
</html>
`

// registerDocs は、GET /docs（ページ）と GET /openapi.json（仕様）を足す。どちらもログインは要らない。
// 仕様は、型を作るときに埋め込んだ openapi.yaml。API の機能ではないので、openapi.yaml には載せない。
func registerDocs(router *gin.Engine, login *DocsLogin) {
	swagger, err := api.GetSwagger()
	if err != nil {
		panic(err)
	}
	spec, err := swagger.MarshalJSON()
	if err != nil {
		panic(err)
	}
	// json.Marshal は、<・>・& を \u003c などに替えるので、値に </script> があっても、スクリプトを閉じられない
	loginJSON, err := json.Marshal(login)
	if err != nil {
		panic(err)
	}
	page := []byte(strings.Replace(docsPage, "DOCS_LOGIN", string(loginJSON), 1))
	router.GET("/docs", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html; charset=utf-8", page)
	})
	router.GET("/openapi.json", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", spec)
	})
}
