// seed は、架空の店舗データを作って DB に入れる。接続先は環境変数 DATABASE_URL。
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"storechat/internal/db"
	"storechat/internal/seed"
)

func main() {
	ctx := context.Background()
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	started := time.Now()
	log.Print("データを作っています。")
	err = seed.Load(ctx, pool, seed.Generate(seed.Default()), time.Now())
	switch {
	case errors.Is(err, seed.ErrNotEmpty):
		log.Print("データはすでにあります。変えません。")
	case err != nil:
		log.Fatal(err)
	default:
		log.Printf("データを入れました（%s）。", time.Since(started).Round(time.Second))
	}
}
