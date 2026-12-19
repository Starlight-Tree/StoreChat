package main

// レジの API から受け取る段（docs/adr/0046-source-systems.md）。置き場の手前に足す。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"google.golang.org/api/idtoken"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/posapi"
)

// posAPIURL は、レジの API の場所を、POS_API_URL から受け取る。
func posAPIURL(getenv func(string) string) (string, error) {
	url := getenv("POS_API_URL")
	if url == "" {
		return "", errors.New("環境変数 POS_API_URL がありません")
	}
	return url, nil
}

// newPipeline は、run の段を並べる。レジの API の場所（POS_API_URL）が無ければ、受け取る段は飛ばす。
func newPipeline(getenv func(string) string, receive, load, aggregate, deliver, check func(context.Context) error) pipeline {
	if _, err := posAPIURL(getenv); err != nil {
		receive = nil
	}
	return pipeline{receive: receive, load: load, aggregate: aggregate, deliver: deliver, check: check}
}

// newRegister は、レジの API につなぐ。https の相手（公開していない Cloud Run のサービス）には、ID トークンを付ける。
func newRegister(ctx context.Context, url string) (*posapi.Client, error) {
	client := &http.Client{}
	if strings.HasPrefix(url, "https://") {
		authorized, err := idtoken.NewClient(ctx, url)
		if err != nil {
			return nil, fmt.Errorf("レジの API の認証の準備ができません: %w", err)
		}
		client = authorized
	}
	client.Timeout = 2 * time.Minute
	return posapi.New(url, client)
}

// receiveStage は、レジから、表 × 月のファイルを受け取って、置き場に置く。
func receiveStage(ctx context.Context, c *landingConnections, options runOptions) error {
	started := time.Now()
	url, err := posAPIURL(c.getenv)
	if err != nil {
		return err
	}
	register, err := newRegister(ctx, url)
	if err != nil {
		return err
	}
	tasks, err := warehouse.PlanReceive(ctx, register, options.LatestOnly)
	if err != nil {
		return err
	}
	if err := warehouse.ReceiveAll(ctx, register, c.files, tasks, options.Workers); err != nil {
		return err
	}
	slog.Info("レジから受け取りました", "workers", options.Workers, "latest_only", options.LatestOnly, "tasks", len(tasks), "seconds", time.Since(started).Seconds())
	return nil
}
