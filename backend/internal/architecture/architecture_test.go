// Package architecture は、機能どうしの import の規則（docs/adr/0032-feature-modules.md、
// docs/adr/0033-feature-entrances.md）を、コードで確かめる。
// テストのファイル（_test.go）は、本物の DB などにつなぐので、見ない。
package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePrefix = "storechat/internal/"

// 機能のルートと、そのルートが import してよい、ほかの機能のルート
var roots = map[string][]string{
	"access":     {},
	"analytics":  {"access"},
	"forecast":   {"access"},
	"usage":      {},
	"auth":       {"access"},
	"chat":       {"access", "analytics", "forecast", "usage", "preference"},
	"warehouse":  {},
	"home":       {},
	"preference": {"analytics"},
}

// ルートが使ってはいけない外部の技術
var technologies = []string{"github.com/jackc/pgx", "github.com/gin-gonic/gin", "github.com/anthropics/", "google.golang.org/genai", "firebase.google.com", "cloud.google.com/go/bigquery", "net/http"}

// 規則の外にあるインフラの補助（テスト用の道具、DB への接続、架空のデータ）
var outside = map[string]bool{"architecture": true, "db": true, "dbtest": true, "authtest": true, "seed": true}

// パッケージの種類
type kind int

const (
	infra       kind = iota // 上の outside 以外の、規則のないもの
	root                    // 機能のルート
	child                   // 機能の子フォルダ（postgres・claude・identity）
	entrance                // 機能の入口（<機能>/http）
	contract                // 契約（http/api。openapi.yaml から作った型）
	composition             // 入口の組み立て（http）
	kit                     // 入口の共通部（httpkit）
)

type pkg struct {
	path    string // internal からの相対（例 analytics/postgres）
	feature string // 機能の名前。機能に属さなければ空
	kind    kind
}

func classify(path string) pkg {
	first, rest, _ := strings.Cut(path, "/")
	p := pkg{path: path, kind: infra}
	if _, ok := roots[first]; ok {
		p.feature = first
		switch {
		case rest == "":
			p.kind = root
		case rest == "http":
			p.kind = entrance
		default:
			p.kind = child
		}
		return p
	}
	switch path {
	case "http":
		p.kind = composition
	case "http/api":
		p.kind = contract
	case "httpkit":
		p.kind = kit
	}
	return p
}

// 機能のルート・入口・組み立て・共通部の、どの種類からも使ってよいか
func (p pkg) isFeature() bool { return p.feature != "" }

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

// 機能のフォルダには、AI への指示を直接書いた CLAUDE.md がある。AGENTS.md は置かない（docs/adr/0073-claude-md-only.md）
func TestEveryFeatureHasItsGuide(t *testing.T) {
	for feature := range roots {
		guide, err := os.ReadFile(filepath.Join("..", feature, "CLAUDE.md"))
		if err != nil {
			t.Errorf("%s: CLAUDE.md がありません: %v", feature, err)
		} else if text := strings.TrimSpace(string(guide)); text == "" || text == "@AGENTS.md" {
			t.Errorf("%s: CLAUDE.md に、指示を直接書く（今: %q）", feature, text)
		}
		if _, err := os.Stat(filepath.Join("..", feature, "AGENTS.md")); err == nil {
			t.Errorf("%s: AGENTS.md は置かない（指示は CLAUDE.md に書く）", feature)
		}
	}
}

// check は、self が imported を import してよいかを調べ、だめなら、その理由を返す。
func check(self pkg, imported string) string {
	if !strings.HasPrefix(imported, modulePrefix) {
		if self.kind == root {
			for _, technology := range technologies {
				if strings.HasPrefix(imported, technology) {
					return "ルートは、外部の技術を使わない"
				}
			}
		}
		return ""
	}
	target := classify(strings.TrimPrefix(imported, modulePrefix))

	// 入口の組み立て（http）を使ってよいのは、cmd だけ
	if target.kind == composition {
		return "入口の組み立て（http）は、cmd だけが使う"
	}
	// 契約（http/api）と共通部（httpkit）を使ってよいのは、入口の側だけ
	if target.kind == contract || target.kind == kit {
		switch self.kind {
		case entrance, composition, contract, kit:
			return ""
		}
		return "契約（http/api）と共通部（httpkit）は、入口の側だけが使う"
	}

	switch self.kind {
	case root:
		if target.kind == child || target.kind == entrance {
			return "ルートは、子フォルダを使わない"
		}
		if target.isFeature() && target.feature != self.feature && !allowed(self.feature, target.feature) {
			return "このルートが使ってよい、ほかのルートではない"
		}
		if target.kind == infra {
			return "ルートは、インフラ（db など）を使わない"
		}
	case child, entrance:
		if (target.kind == child || target.kind == entrance) && target.path != self.path {
			return "子フォルダは、ほかの子フォルダを使わない"
		}
	case composition, kit:
		if target.kind == child || target.kind == entrance {
			return "入口の組み立てと共通部は、子フォルダを使わない（作って渡すのは cmd）"
		}
	}
	return ""
}

func allowed(from, to string) bool {
	return slices.Contains(roots[from], to)
}
