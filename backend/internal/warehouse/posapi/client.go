// Package posapi は、レジの CSV の API を呼ぶ（docs/adr/0046-source-systems.md）。型と規則は、親の warehouse にある。
package posapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"storechat/internal/warehouse"
)

// errStartOver は、依頼からやり直す失敗（URL の期限切れと、作成の失敗）。
var errStartOver = errors.New("依頼からやり直します")

const maxBody = 256 << 20 // 1 つの答えで読む上限

// Client は、レジの API を呼ぶ。
type Client struct {
	base *url.URL
	http *http.Client

	Attempts  int           // 1 つの依頼（と、依頼からのやり直し）の回数の上限
	PollEvery time.Duration // 出来たかを聞く間
	Timeout   time.Duration // 1 つの作成を待つ上限（待った長さの合計）
	// Sleep は、d だけ待つ（テストで差し替える）。
	Sleep func(ctx context.Context, d time.Duration) error
}

var _ warehouse.Register = (*Client)(nil)

// New は、base（例: https://…run.app）のレジを呼ぶ。認証が要るときは、認証を付ける client を渡す。
func New(base string, client *http.Client) (*Client, error) {
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("レジの API の場所が、URL の形ではありません: %q", base)
	}
	return &Client{base: parsed, http: client, Attempts: 5, PollEvery: 2 * time.Second, Timeout: 10 * time.Minute, Sleep: sleep}, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// backoff は、n 回目のやり直しの前に待つ長さ（1 秒、2 秒、4 秒…）。
func backoff(n int) time.Duration { return time.Second << (n - 1) }

// Period は、レジのデータがある最初の月と最後の月を返す。
func (c *Client) Period(ctx context.Context) (first, last warehouse.Month, err error) {
	var days struct {
		FirstDay string `json:"first_day"`
		LastDay  string `json:"last_day"`
	}
	if err := c.json(ctx, http.MethodGet, "/period", nil, &days); err != nil {
		return first, last, err
	}
	month := func(day string) (warehouse.Month, error) {
		parsed, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return warehouse.Month{}, fmt.Errorf("レジの期間の日付を読めません: %q", day)
		}
		return warehouse.ParseMonth(parsed.Format("2006-01"))
	}
	if first, err = month(days.FirstDay); err != nil {
		return first, last, err
	}
	last, err = month(days.LastDay)
	return first, last, err
}

// Export は、表のその月（一覧の表は全部）の作成を依頼し、出来るのを待って受け取り、gzip を解いた CSV と、
// レジが返した件数・合計を返す。URL の期限が切れたときと、作成が失敗したときは、依頼からやり直す。
func (c *Client) Export(ctx context.Context, table warehouse.Table, month warehouse.Month) ([]byte, warehouse.Manifest, error) {
	request := struct {
		Table string `json:"table"`
		From  string `json:"from,omitempty"`
		To    string `json:"to,omitempty"`
	}{Table: table.Name}
	if !table.Whole {
		request.From = month.Start().Format(time.DateOnly)
		request.To = month.End().AddDate(0, 0, -1).Format(time.DateOnly)
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, warehouse.Manifest{}, err
	}

	var waited time.Duration
	for attempt := 1; ; attempt++ {
		content, manifest, err := c.exportOnce(ctx, body, &waited)
		if !errors.Is(err, errStartOver) || attempt >= c.Attempts {
			return content, manifest, err
		}
		if err := c.Sleep(ctx, backoff(attempt)); err != nil {
			return nil, warehouse.Manifest{}, err
		}
	}
}

// exportOnce は、依頼から受け取りまでを 1 回流す。waited は、出来るのを待った長さの合計。
func (c *Client) exportOnce(ctx context.Context, body []byte, waited *time.Duration) ([]byte, warehouse.Manifest, error) {
	var none warehouse.Manifest
	var created struct {
		ID string `json:"id"`
	}
	if err := c.json(ctx, http.MethodPost, "/exports", body, &created); err != nil {
		return nil, none, err
	}
	for {
		var state struct {
			Status string           `json:"status"`
			Rows   int64            `json:"rows"`
			Sums   map[string]int64 `json:"sums"`
			URL    string           `json:"url"`
		}
		if err := c.json(ctx, http.MethodGet, "/exports/"+url.PathEscape(created.ID), nil, &state); err != nil {
			return nil, none, err
		}
		switch state.Status {
		case "done":
			content, err := c.download(ctx, state.URL)
			return content, warehouse.Manifest{Rows: state.Rows, Sums: state.Sums}, err
		case "failed":
			return nil, none, fmt.Errorf("レジが、CSV の作成に失敗しました: %w", errStartOver)
		case "processing":
			if *waited >= c.Timeout {
				return nil, none, fmt.Errorf("%s 待っても、CSV が出来ません", c.Timeout)
			}
			if err := c.Sleep(ctx, c.PollEvery); err != nil {
				return nil, none, err
			}
			*waited += c.PollEvery
		default:
			return nil, none, fmt.Errorf("レジの状態が分かりません: %q", state.Status)
		}
	}
}

func (c *Client) download(ctx context.Context, link string) ([]byte, error) {
	compressed, err := c.do(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("ファイルを解けません: %w", err)
	}
	content, err := io.ReadAll(io.LimitReader(reader, maxBody))
	if err != nil {
		return nil, fmt.Errorf("ファイルを解けません: %w", err)
	}
	return content, nil
}

// json は、依頼して、答えの JSON を into に読む。
func (c *Client) json(ctx context.Context, method, path string, body []byte, into any) error {
	content, err := c.do(ctx, method, path, body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(content, into); err != nil {
		return fmt.Errorf("レジの答えを読めません: %w", err)
	}
	return nil
}

// do は、1 つの依頼を流し、答えの本文を返す。5xx と接続の失敗は、間を広げてやり直す。4xx はやり直さない。
// 410（期限切れ）は、依頼からやり直す失敗にする。
func (c *Client) do(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	link, err := url.Parse(path)
	if err != nil {
		return nil, fmt.Errorf("レジの URL を読めません: %w", err)
	}
	target := c.base.ResolveReference(link).String()
	for attempt := 1; ; attempt++ {
		content, status, err := c.send(ctx, method, target, body)
		switch {
		case err != nil:
		case status == http.StatusGone:
			return nil, fmt.Errorf("URL の期限が切れています: %w", errStartOver)
		case status >= 500:
			err = fmt.Errorf("レジが %d を返しました", status)
		case status < 200 || status >= 300:
			return nil, fmt.Errorf("レジが %s %s に %d を返しました", method, link.Path, status)
		default:
			return content, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt >= c.Attempts {
			return nil, fmt.Errorf("%d 回やり直しても、%s %s が失敗しました: %w", attempt, method, link.Path, err)
		}
		if err := c.Sleep(ctx, backoff(attempt)); err != nil {
			return nil, err
		}
	}
}

func (c *Client) send(ctx context.Context, method, target string, body []byte) ([]byte, int, error) {
	request, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return nil, 0, err
	}
	return content, response.StatusCode, nil
}
