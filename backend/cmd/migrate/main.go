// migrate は、テーブルとビューを作る。接続先は環境変数 DATABASE_URL。
package main

import (
	"context"
	"log"
	"os"

	"storechat/internal/db"
)

func main() {
	ctx := context.Background()
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	applied, err := db.Migrate(ctx, pool)
	if err != nil {
		log.Fatal(err)
	}
	if len(applied) == 0 {
		log.Print("適用する migration はありません。")
		return
	}
	for _, name := range applied {
		log.Printf("適用しました: %s", name)
	}
}
