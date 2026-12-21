// Package datastream は、Datastream のストリームを再開・停止する（docs/adr/0047-source-databases-cdc.md）。
// 型と規則は、親の warehouse にある。
package datastream

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	api "google.golang.org/api/datastream/v1"
	"google.golang.org/api/googleapi"
)

const (
	running = "RUNNING"
	paused  = "PAUSED"
)

// Client は、1 本のストリームを操作する。
type Client struct {
	service *api.Service
	name    string // projects/…/locations/…/streams/…

	PollEvery time.Duration // 状態を聞く間
	Limit     time.Duration // 状態が変わるまで待つ上限
}

// New は、name のストリームを操作する。
func New(service *api.Service, name string) *Client {
	return &Client{service: service, name: name, PollEvery: 10 * time.Second, Limit: 10 * time.Minute}
}

// Resume は、ストリームを再開（はじめてなら開始）し、動き出すまで待つ。
func (c *Client) Resume(ctx context.Context) error { return c.change(ctx, running) }

// Pause は、ストリームを停止し、止まるまで待つ。
func (c *Client) Pause(ctx context.Context) error { return c.change(ctx, paused) }

// change は、ストリームの状態を target にする。すでにその状態（停止は、未開始も含む）なら、何もしない。
func (c *Client) change(ctx context.Context, target string) error {
	ctx, cancel := context.WithTimeout(ctx, c.Limit)
	defer cancel()

	state, err := c.state(ctx)
	if err != nil {
		return err
	}
	if state == target || (target == paused && state == "NOT_STARTED") {
		return nil
	}
	late := func() error {
		return fmt.Errorf("ストリームが %s になりません（いまは %s）: %w", target, state, ctx.Err())
	}

	for {
		_, err := c.service.Projects.Locations.Streams.Patch(c.name, &api.Stream{State: target}).
			UpdateMask("state").Context(ctx).Do()
		if err == nil {
			break
		}
		// 409 は、前の操作（作成を含む）の途中。間を空けてやり直す
		if answer, ok := errors.AsType[*googleapi.Error](err); !ok || answer.Code != http.StatusConflict {
			return fmt.Errorf("ストリームを %s にできません: %w", target, err)
		}
		if !c.wait(ctx) {
			return late()
		}
	}

	for {
		if !c.wait(ctx) {
			return late()
		}
		now, err := c.state(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return late()
			}
			return err
		}
		state = now
		switch state {
		case target:
			return nil
		case "FAILED", "FAILED_PERMANENTLY":
			return fmt.Errorf("ストリームが %s になりました", state)
		}
	}
}

func (c *Client) state(ctx context.Context) (string, error) {
	stream, err := c.service.Projects.Locations.Streams.Get(c.name).Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("ストリームの状態を読めません: %w", err)
	}
	return stream.State, nil
}

// wait は、次に聞くまで待つ。ctx が終わったら false。
func (c *Client) wait(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(c.PollEvery):
		return true
	}
}
