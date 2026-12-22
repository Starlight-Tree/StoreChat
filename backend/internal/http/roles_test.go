package http_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	httpapi "storechat/internal/http"
	"storechat/internal/http/api"
)

// specWith は、paths だけを差し替えた、小さな API 仕様。全体の既定は、ログインしていればだれでも。
func specWith(t *testing.T, paths string) *openapi3.T {
	t.Helper()
	spec, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: 3.1.0
info: {title: test, version: "1"}
security:
  - bearerAuth: []
paths:` + paths + `
components:
  securitySchemes:
    bearerAuth: {type: http, scheme: bearer}
`))
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

// D-18: API 仕様の操作に書いた役割から、「操作 → 役割」の表ができる（docs/adr/0051-role-pages.md）
func TestRolesComeFromTheSpec(t *testing.T) {
	got, err := httpapi.RolesOf(specWith(t, `
  /usage/daily:
    get:
      security:
        - bearerAuth: [hq]
      responses: {"200": {description: ok}}
  /conversations/{conversation_id}:
    get:
      responses: {"200": {description: ok}}
    delete:
      security:
        - bearerAuth: [hq, manager]
      responses: {"204": {description: ok}}
  /sales:
    get:
      responses: {"200": {description: ok}}
  /login:
    post:
      security: []
      responses: {"200": {description: ok}}`))
	if err != nil {
		t.Fatal(err)
	}
	// 役割を書いていない操作（全体の既定・ログインなし）は、表に載らない。経路は、Gin の書き方（:名前）
	want := httpapi.Roles{
		"GET /usage/daily":                       {"hq"},
		"DELETE /conversations/:conversation_id": {"hq", "manager"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("得た: %v\n期待: %v", got, want)
	}
}

// D-18: 知らない役割名があると、表を作らずにエラーを返す（起動を止める）
func TestAnUnknownRoleStopsTheStart(t *testing.T) {
	_, err := httpapi.RolesOf(specWith(t, `
  /usage/daily:
    get:
      security:
        - bearerAuth: [admin]
      responses: {"200": {description: ok}}`))
	if err == nil || !strings.Contains(err.Error(), "admin") || !strings.Contains(err.Error(), "GET /usage/daily") {
		t.Errorf("役割名と操作を挙げたエラーが要ります。得た: %v", err)
	}
}

// D-18: API に埋め込んだ仕様から、表を作れる
func TestTheEmbeddedSpecHasKnownRolesOnly(t *testing.T) {
	spec, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := httpapi.RolesOf(spec); err != nil {
		t.Error(err)
	}
}
