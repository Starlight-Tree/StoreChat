// migrate は、テーブルとビューを作る。接続先は環境変数 DATABASE_URL。
package main

import (
	"context"
	"log/slog"
	"os"

	"storechat/internal/db"
	"storechat/internal/logging"
)

func main() {
	logging.Setup()
	ctx := context.Background()
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		logging.Fatal(err)
	}
	defer pool.Close()

	applied, err := db.Migrate(ctx, pool)
	if err != nil {
		logging.Fatal(err)
	}
	if len(applied) == 0 {
		slog.Info("適用する migration はありません。")
		return
	}
	for _, name := range applied {
		slog.Info("migration を適用しました", "name", name)
	}
}
