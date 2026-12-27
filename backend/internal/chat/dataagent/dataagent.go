// Package dataagent は、BigQuery の会話型分析（Conversational Analytics API）に、質問に合う SQL を書いて流させる
// （docs/adr/0072-bigquery-fallback.md）。表の説明や言葉の定義は、エージェントの側にある。型と規則は、親の chat にある。
package dataagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"google.golang.org/api/impersonate"
	"google.golang.org/api/option"
	htransport "google.golang.org/api/transport/http"

	"storechat/internal/chat"
)

const scope = "https://www.googleapis.com/auth/cloud-platform"

// 読む返事の大きさの上限
const maxAnswer = 16 << 20

// エージェントの名前。場所は、接続先の名前に入るので、英小文字・数字・ハイフンだけ
var agentName = regexp.MustCompile(`^(projects/[a-z0-9-]+/locations/([a-z0-9-]+))/dataAgents/[a-z0-9-]+$`)

// Client は、1 つのエージェントに質問する。
type Client struct {
	http  *http.Client
	url   string // 質問を送る先
	agent string
}

// New は、agent（projects/…/locations/…/dataAgents/…）に質問する Client を作る。接続先は、エージェントのある場所。
func New(ctx context.Context, agent string, options ...option.ClientOption) (*Client, error) {
	parts := agentName.FindStringSubmatch(agent)
	if parts == nil {
		return nil, fmt.Errorf("調べる AI の名前は projects/…/locations/…/dataAgents/… の形にしてください: %q", agent)
	}
	parent, location := parts[1], parts[2]
	client, endpoint, err := htransport.NewClient(ctx, append([]option.ClientOption{option.WithScopes(scope)}, options...)...)
	if err != nil {
		return nil, fmt.Errorf("調べる AI につながりません: %w", err)
	}
	if endpoint == "" {
		endpoint = "https://geminidataanalytics-" + location + ".googleapis.com"
	}
	return &Client{http: client, url: endpoint + "/v1/" + parent + ":chat", agent: agent}, nil
}

// As は、account（調べる AI 専用のサービスアカウント）になりかわって呼ぶ設定を返す。SQL は、呼んだ人の権限で流れるので、
// API 自身のサービスアカウントには、BigQuery を読む権限を付けずに済む。options は、トークンをもらう先への接続の設定。
func As(ctx context.Context, account string, options ...option.ClientOption) (option.ClientOption, error) {
	source, err := impersonate.CredentialsTokenSource(ctx, impersonate.CredentialsConfig{TargetPrincipal: account, Scopes: []string{scope}}, options...)
	if err != nil {
		return nil, fmt.Errorf("調べる AI のサービスアカウントになりかわれません: %w", err)
	}
	return option.WithTokenSource(source), nil
}

// prompt は、送る文。最終日は、エージェントの説明にも書いてあるが、データを足したあとも合うように、毎回渡す。
func prompt(question string, data chat.DataPeriod) string {
	return fmt.Sprintf("%s\n\n（データの最終日は %s です。「今月」「先月」などは、この日を基準に読んでください。"+
		"結果の列の名前は、period_start と period_end のほかは、日本語の別名にしてください。）",
		question, data.Last.Format(time.DateOnly))
}

type failure struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Text    string `json:"text"`
}

func (f *failure) Error() string {
	return fmt.Sprintf("調べる AI の失敗: %d %s%s", f.Code, f.Message, f.Text)
}

// message は、返事の 1 つ。使う項目だけ。AI が書いた文（text）は読まない。
type message struct {
	Error         *failure `json:"error"`
	SystemMessage struct {
		Error *failure `json:"error"`
		Data  struct {
			GeneratedSQL string `json:"generatedSql"`
			MatchedQuery *struct {
				ExampleQuery struct {
					SQLQuery string `json:"sqlQuery"`
				} `json:"exampleQuery"`
			} `json:"matchedQuery"`
			Result *struct {
				Data   []map[string]any `json:"data"`
				Schema struct {
					Fields []struct {
						Name string `json:"name"`
						Type string `json:"type"`
					} `json:"fields"`
				} `json:"schema"`
			} `json:"result"`
		} `json:"data"`
	} `json:"systemMessage"`
}

// Explore は、質問を送り、返った最後の表と、その SQL を返す。表が無ければエラー。
func (c *Client) Explore(ctx context.Context, question string, data chat.DataPeriod) (chat.Explored, error) {
	messages, err := c.send(ctx, prompt(question, data))
	if err != nil {
		return chat.Explored{}, err
	}
	var found *chat.Explored
	var failed error
	sql := "" // いちばん新しい SQL。見本がそのまま流れたときは、見本の SQL
	for _, one := range messages {
		for _, f := range []*failure{one.Error, one.SystemMessage.Error} {
			if f != nil {
				failed = f
			}
		}
		content := one.SystemMessage.Data
		if content.GeneratedSQL != "" {
			sql = content.GeneratedSQL
		}
		if content.MatchedQuery != nil {
			sql = content.MatchedQuery.ExampleQuery.SQLQuery
		}
		if content.Result == nil {
			continue
		}
		table := chat.Explored{SQL: sql}
		for _, field := range content.Result.Schema.Fields {
			table.Columns = append(table.Columns, chat.ExploredColumn{Name: field.Name, Kind: kindOf(field.Type)})
		}
		for _, values := range content.Result.Data {
			row := make([]string, len(table.Columns))
			for i, column := range table.Columns {
				row[i] = text(values[column.Name])
			}
			table.Rows = append(table.Rows, row)
		}
		found = &table
	}
	switch {
	case found != nil: // 途中で失敗しても、書き直して返った表は使う
		return *found, nil
	case failed != nil:
		return chat.Explored{}, failed
	}
	return chat.Explored{}, errors.New("調べる AI が、表を返しませんでした")
}

func (c *Client) send(ctx context.Context, text string) ([]message, error) {
	body, err := json.Marshal(map[string]any{
		"messages":         []any{map[string]any{"userMessage": map[string]any{"text": text}}},
		"dataAgentContext": map[string]any{"dataAgent": c.agent},
	})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("調べる AI を呼べません: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	reader := io.LimitReader(response.Body, maxAnswer)
	if response.StatusCode != http.StatusOK {
		head, _ := io.ReadAll(io.LimitReader(reader, 500))
		return nil, fmt.Errorf("調べる AI の失敗: HTTP %d %s", response.StatusCode, head)
	}
	var messages []message
	decoder := json.NewDecoder(reader)
	decoder.UseNumber() // 大きい数を、丸めずに文字にする
	if err := decoder.Decode(&messages); err != nil {
		return nil, fmt.Errorf("調べる AI の返事を読めません: %w", err)
	}
	return messages, nil
}

// kindOf は、BigQuery の型を、列の種類にする。
func kindOf(bigQueryType string) chat.ColumnKind {
	switch bigQueryType {
	case "INTEGER", "INT64", "FLOAT", "FLOAT64", "NUMERIC", "BIGNUMERIC":
		return chat.NumberColumn
	case "BOOLEAN", "BOOL":
		return chat.BooleanColumn
	}
	return chat.TextColumn
}

// text は、値を文字にする。値がなければ空。
func text(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.Number:
		return v.String()
	}
	raw, err := json.Marshal(value) // true・false と、配列など
	if err != nil {
		return ""
	}
	return string(raw)
}
