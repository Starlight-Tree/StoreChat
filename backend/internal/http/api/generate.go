// Package api は、openapi.yaml から自動で作った型と受け口を持つ。api.gen.go は手で直さない。
package api

//go:generate go tool oapi-codegen -config config.yaml ../../../../openapi.yaml
