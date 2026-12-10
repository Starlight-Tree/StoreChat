// StoreChat の API。設定は環境変数で受け取る。
//
//	DATABASE_URL  PostgreSQL の接続先
//	JWT_SECRET         トークンの署名の鍵（32 バイト以上）
//	ANTHROPIC_API_KEY  Claude API のキー。無いと、チャットは 502 を返す
//	ANTHROPIC_MODEL    使うモデル（省くと docs/adr/0008-chat-model.md のもの）
//	PORT               待ち受けるポート（省くと 8080）
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"storechat/internal/analytics"
	"storechat/internal/auth"
	"storechat/internal/chat"
	"storechat/internal/db"
	"storechat/internal/server"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tokens, err := auth.NewTokens([]byte(os.Getenv("JWT_SECRET")), time.Now)
	if err != nil {
		return err
	}
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	model := os.Getenv("ANTHROPIC_MODEL")
	if model == "" {
		model = chat.DefaultModel
	}
	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		log.Print("ANTHROPIC_API_KEY がないので、チャットは使えません。")
	}
	sales := analytics.NewSales(pool)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	httpServer := &http.Server{
		Addr: ":" + port,
		Handler: server.New(server.Options{
			Users:  auth.NewUsers(pool),
			Tokens: tokens,
			Sales:  sales,
			Chat:   chat.NewService(chat.Options{AI: chat.NewClaude(model), Sales: sales}),
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	failed := make(chan error, 1)
	go func() { failed <- httpServer.ListenAndServe() }()
	log.Printf("listening on :%s", port)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
