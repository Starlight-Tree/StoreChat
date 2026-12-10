// StoreChat の API。設定は環境変数で受け取る。
//
//	DATABASE_URL  PostgreSQL の接続先
//	JWT_SECRET    トークンの署名の鍵（32 バイト以上）
//	PORT          待ち受けるポート（省くと 8080）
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

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	httpServer := &http.Server{
		Addr: ":" + port,
		Handler: server.New(server.Options{
			Users:  auth.NewUsers(pool),
			Tokens: tokens,
			Sales:  analytics.NewSales(pool),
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
