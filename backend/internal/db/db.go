// Package db は、PostgreSQL への接続と、migration を持つ。
package db

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"slices"

	"cloud.google.com/go/alloydbconn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/migrations"
)

// Connect は接続のプールを作り、つながることを確かめる。
// 環境変数 ALLOYDB_INSTANCE があれば、AlloyDB のコネクタを通してそのインスタンスにつなぐ
// （本番。docs/adr/0010-publishing.md）。url のホストは使わず、ユーザー・パスワード・DB 名だけを使う。
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		// 元のエラーは接続文字列を含みうるので、出さない
		return nil, fmt.Errorf("DB の接続文字列が読めません")
	}
	if instance := os.Getenv("ALLOYDB_INSTANCE"); instance != "" {
		if err := dialThroughAlloyDB(ctx, config, instance); err != nil {
			return nil, err
		}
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

// 通信は、コネクタが暗号化して、接続する側の権限（サービスアカウント）を確かめる
func dialThroughAlloyDB(ctx context.Context, config *pgxpool.Config, instance string) error {
	// WithLazyRefresh: Cloud Run は要求の間に CPU が絞られるので、証明書は接続のときに取り直す
	dialer, err := alloydbconn.NewDialer(ctx, alloydbconn.WithLazyRefresh())
	if err != nil {
		return fmt.Errorf("AlloyDB のコネクタを準備できません: %w", err)
	}
	config.ConnConfig.TLSConfig = nil
	config.ConnConfig.Fallbacks = nil
	config.ConnConfig.DialFunc = func(ctx context.Context, _, _ string) (net.Conn, error) {
		// AlloyDB Express は、公開の DNS 名でつなぐ
		return dialer.Dial(ctx, instance, alloydbconn.WithPublicIP())
	}
	// ホスト名はコネクタが使わないので、名前の解決をしない
	config.ConnConfig.LookupFunc = func(context.Context, string) ([]string, error) { return []string{"127.0.0.1"}, nil }
	return nil
}
