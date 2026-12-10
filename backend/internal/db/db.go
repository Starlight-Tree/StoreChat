// Package db は、PostgreSQL への接続と、migration を持つ。
package db

import (
	"context"
	"fmt"
	"io/fs"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/migrations"
)

// Connect は接続のプールを作り、つながることを確かめる。
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		// 元のエラーは接続文字列を含みうるので、出さない
		return nil, fmt.Errorf("DB の接続文字列が読めません")
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("DB の接続プールを作れません: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("DB につながりません: %w", err)
	}
	return pool, nil
}

// Migrate は、まだ実行していない SQL ファイルを番号順に実行し、実行したファイル名を返す。
// 1 ファイルを 1 トランザクションにする。
func Migrate(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	_, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now())`)
	if err != nil {
		return nil, fmt.Errorf("schema_migrations を作れません: %w", err)
	}

	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)

	var applied []string
	for _, name := range names {
		ran, err := apply(ctx, pool, name)
		if err != nil {
			return applied, fmt.Errorf("%s: %w", name, err)
		}
		if ran {
			applied = append(applied, name)
		}
	}
	return applied, nil
}

func apply(ctx context.Context, pool *pgxpool.Pool, name string) (bool, error) {
	sql, err := migrations.Files.ReadFile(name)
	if err != nil {
		return false, err
	}
	ran := false
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// 同時に 2 つ流しても、順番に実行されるようにする
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('storechat.migrate'))"); err != nil {
			return err
		}
		var done bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)", name).Scan(&done); err != nil {
			return err
		}
		if done {
			return nil
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (name) VALUES ($1)", name)
		ran = err == nil
		return err
	})
	return ran, err
}
