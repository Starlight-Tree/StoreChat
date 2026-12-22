package http

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/getkin/kin-openapi/openapi3"

	"storechat/internal/access"
)

// 役割ごとに、使える操作を分ける（docs/adr/0051-role-pages.md）。
// どの役割が使えるかは、API 仕様（openapi.yaml）の操作の security に書く。コードには、表を持たない。

// Roles は、「メソッドと経路」（例 "GET /usage/daily"。経路は Gin の書き方）から、その操作を使える役割への表。
// 載っていない操作は、ログインしていれば、だれでも使える。
type Roles map[string][]string

var knownRoles = []string{access.RoleHQ, access.RoleManager}

var pathParameter = regexp.MustCompile(`\{([^}]+)\}`)

// RolesOf は、spec の操作の security に書いた役割名から、表を作る。
// 操作に security がなければ、全体の既定を使う。知らない役割名があれば、表を作らずにエラーを返す。
func RolesOf(spec *openapi3.T) (Roles, error) {
	roles := Roles{}
	for path, item := range spec.Paths.Map() {
		for method, operation := range item.Operations() {
			requirements := spec.Security
			if operation.Security != nil {
				requirements = *operation.Security
			}
			key := method + " " + pathParameter.ReplaceAllString(path, ":$1")
			for _, requirement := range requirements {
				for _, names := range requirement {
					for _, name := range names {
						if !slices.Contains(knownRoles, name) {
							return nil, fmt.Errorf("API 仕様の %s に、知らない役割 %q があります", key, name)
						}
						if !slices.Contains(roles[key], name) {
							roles[key] = append(roles[key], name)
						}
					}
				}
			}
		}
	}
	return roles, nil
}
