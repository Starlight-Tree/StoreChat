// Package architecture は、機能どうしの import の規則（docs/adr/0032-feature-modules.md）を、コードで確かめる。
// テストのファイル（_test.go）は、本物の DB などにつなぐので、見ない。
package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "storechat/internal/"

// 機能のルートと、そのルートが import してよい、ほかの機能のルート
var roots = map[string][]string{
	"access":    {},
	"analytics": {"access"},
	"forecast":  {"access"},
	"usage":     {},
	"auth":      {"access"},
	"chat":      {"access", "analytics", "forecast", "usage"},
}

// ルートが使ってはいけない外部の技術
var technologies = []string{"github.com/jackc/pgx", "github.com/gin-gonic/gin", "github.com/anthropics/", "firebase.google.com", "net/http"}

// 規則の外にあるインフラの補助（テスト用の道具、DB への接続、架空のデータ）
var outside = map[string]bool{"architecture": true, "db": true, "dbtest": true, "authtest": true, "seed": true}

type pkg struct {
	path    string // internal からの相対（例 analytics/postgres）
	feature string // 機能の名前。機能に属さなければ空
	root    bool   // 機能のルート
	web     bool   // http とその下
}

func classify(path string) pkg {
	first, _, _ := strings.Cut(path, "/")
	p := pkg{path: path}
	if _, ok := roots[first]; ok {
		p.feature, p.root = first, path == first
	}
	p.web = first == "http"
	return p
}

// 機能どうしの import は、ADR-0032 の規則に従う。
func TestImportsFollowTheFeatureRules(t *testing.T) {
	var violations []string
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		dir, err := filepath.Rel("..", filepath.Dir(path))
		if err != nil {
			return err
		}
		dir = filepath.ToSlash(dir)
		if first, _, _ := strings.Cut(dir, "/"); outside[first] {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		self := classify(dir)
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if reason := check(self, imported); reason != "" {
				violations = append(violations, filepath.ToSlash(path)+": "+imported+"（"+reason+"）")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(violations)
	for _, violation := range violations {
		t.Error(violation)
	}
}

// check は、self が imported を import してよいかを調べ、だめなら、その理由を返す。
func check(self pkg, imported string) string {
	if !strings.HasPrefix(imported, modulePrefix) {
		if self.root {
			for _, technology := range technologies {
				if strings.HasPrefix(imported, technology) {
					return "ルートは、外部の技術を使わない"
				}
			}
		}
		return ""
	}
	target := classify(strings.TrimPrefix(imported, modulePrefix))
	switch {
	case target.web && !self.web:
		return "機能は、入口（http）を使わない"
	case self.root:
		if target.feature != "" && !target.root {
			return "ルートは、子フォルダを使わない"
		}
		if target.feature != "" && target.feature != self.feature && !allowed(self.feature, target.feature) {
			return "このルートが使ってよい、ほかのルートではない"
		}
		if target.feature == "" && !target.web {
			return "ルートは、インフラ（db など）を使わない"
		}
	case self.feature != "": // 子フォルダ
		if target.feature != "" && !target.root && target.path != self.path {
			return "子フォルダは、ほかの子フォルダを使わない"
		}
	case self.web:
		if target.feature != "" && !target.root {
			return "入口は、子フォルダを使わない（作って渡すのは cmd）"
		}
	}
	return ""
}

func allowed(from, to string) bool {
	for _, name := range roots[from] {
		if name == to {
			return true
		}
	}
	return false
}
