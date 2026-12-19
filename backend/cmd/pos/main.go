// pos は、模擬のレジの API（docs/adr/0046-source-systems.md）。生成したデータ（ADR-0006）を持ち、
// CSV の作成の依頼・出来たかの確認・ダウンロード・データがある期間に答える。
// 認証は持たない。本番では、公開しない Cloud Run のサービスにして、呼べる相手を絞る。
//
//	PORT  待ち受けるポート（省くと 8080）
package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"storechat/internal/logging"
	"storechat/internal/seed"
)

func main() {
	logging.Setup()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           seed.NewRegister(seed.Generate(seed.Default())).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
	}
	slog.Info("模擬のレジを始めます。", "port", port)
	if err := server.ListenAndServe(); err != nil {
		logging.Fatal(err)
	}
}
