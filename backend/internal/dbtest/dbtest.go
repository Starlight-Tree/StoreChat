// Package dbtest は、本物の PostgreSQL を使うテストのために、テストごとの DB を作る（docs/adr/0005-testing.md）。
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/db"
)

// New は、表とビューだけがある空の DB を作る。テストが終わると消す。
// 接続先は環境変数 TEST_DATABASE_URL。無いときは、飛ばさずに失敗させる。
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Fatal("TEST_DATABASE_URL がありません。開発コンテナで実行してください")
	}
	ctx := context.Background()

	admin, err := db.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "storechat_t_" + hex.EncodeToString(suffix) // 英数字だけ
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("テスト用の DB を消せません: %v", err)
		}
	})

	target, err := url.Parse(base)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL が URL の形ではありません")
	}
	target.Path = "/" + name
	pool, err := db.Connect(ctx, target.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if _, err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// WithFixture は、E2E と同じ小さな既知のデータ（e2e/fixture.sql）を入れた DB を作る。
func WithFixture(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := New(t)
	_, here, _, _ := runtime.Caller(0)
	sql, err := os.ReadFile(filepath.Join(filepath.Dir(here), "..", "..", "e2e", "fixture.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), string(sql)); err != nil {
		t.Fatal(err)
	}
	return pool
}
