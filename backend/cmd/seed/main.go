// seed は、架空の店舗データと、ログインするユーザーを DB に入れる。
//
//	DATABASE_URL   PostgreSQL の接続先
//	DEMO_EMAIL     作るユーザーのメールアドレス
//	DEMO_PASSWORD  そのパスワード（8 文字以上）。どちらかが空なら、ユーザーは作らない
//	MANAGER_EMAIL     作る店長のメールアドレス。空なら、店長は作らない
//	MANAGER_PASSWORD  そのパスワード（8 文字以上）
//	MANAGER_STORE_ID  担当の店舗の番号
//
// -users-only を付けると、ユーザーだけを作る。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/auth"
	"storechat/internal/db"
	"storechat/internal/seed"
)

func main() {
	usersOnly := flag.Bool("users-only", false, "ユーザーだけを作る")
	flag.Parse()
	if err := run(context.Background(), *usersOnly); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, usersOnly bool) error {
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	if !usersOnly {
		if err := loadData(ctx, pool); err != nil {
			return err
		}
	}
	if err := saveUser(ctx, pool, os.Getenv("DEMO_EMAIL"), os.Getenv("DEMO_PASSWORD")); err != nil {
		return err
	}
	return saveManager(ctx, pool, os.Getenv("MANAGER_EMAIL"), os.Getenv("MANAGER_PASSWORD"), os.Getenv("MANAGER_STORE_ID"))
}

func saveManager(ctx context.Context, pool *pgxpool.Pool, email, password, store string) error {
	if email == "" {
		return nil
	}
	if len(password) < 8 {
		return fmt.Errorf("MANAGER_PASSWORD は 8 文字以上にしてください")
	}
	storeID, err := strconv.Atoi(store)
	if err != nil {
		return fmt.Errorf("MANAGER_STORE_ID は店舗の番号にしてください")
	}
	if err := auth.NewUsers(pool).SaveManager(ctx, email, password, storeID); err != nil {
		return err
	}
	log.Print("店長のユーザーを作りました。")
	return nil
}

func loadData(ctx context.Context, pool *pgxpool.Pool) error {
	started := time.Now()
	log.Print("データを作っています。")
	err := seed.Load(ctx, pool, seed.Generate(seed.Default()), time.Now())
	if errors.Is(err, seed.ErrNotEmpty) {
		log.Print("データはすでにあります。変えません。")
		return nil
	}
	if err != nil {
		return err
	}
	log.Printf("データを入れました（%s）。", time.Since(started).Round(time.Second))
	return nil
}

func saveUser(ctx context.Context, pool *pgxpool.Pool, email, password string) error {
	if email == "" || password == "" {
		log.Print("DEMO_EMAIL か DEMO_PASSWORD が空なので、ユーザーは作りません。")
		return nil
	}
	if len(password) < 8 {
		return fmt.Errorf("DEMO_PASSWORD は 8 文字以上にしてください")
	}
	if err := auth.NewUsers(pool).Save(ctx, email, password); err != nil {
		return err
	}
	log.Print("ユーザーを作りました。")
	return nil
}
