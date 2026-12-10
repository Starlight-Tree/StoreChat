// Package migrations は、テーブルとビューを作る SQL を持つ。番号順に実行する。
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
