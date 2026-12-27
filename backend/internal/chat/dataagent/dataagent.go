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
	"strings"
	"time"

	"google.golang.org/api/impersonate"
	"google.golang.org/api/option"
	htransport "google.golang.org/api/transport/http"

	"storechat/internal/chat"
	"storechat/internal/usage"
)

const scope = "https://www.googleapis.com/auth/cloud-platform"

// 読む返事の大きさの上限
const maxAnswer = 16 << 20

// エージェントの名前。場所は、接続先の名前に入るので、英小文字・数字・ハイフンだけ
var agentName = regexp.MustCompile(`^(projects/[a-z0-9-]+/locations/([a-z0-9-]+))/dataAgents/[a-z0-9-]+$`)

// Client は、1 つのエージェントに質問する。
type Client struct {
	http     *http.Client
	url      string // 質問を送る先
	settings string // エージェントの設定を読む先
	agent    string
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
	return &Client{http: client, url: endpoint + "/v1/" + parent + ":chat", settings: endpoint + "/v1/" + agent, agent: agent}, nil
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
// 小数の桁は、決めないと整数に丸めることがあり、2 回の結果を細かく比べられない（docs/adr/0074-explore-twice.md）。
func prompt(question string, data chat.DataPeriod) string {
	return fmt.Sprintf("%s\n\n（データの最終日は %s です。「今月」「先月」などは、この日を基準に読んでください。"+
		"結果の列の名前は、period_start と period_end のほかは、日本語の別名にしてください。割り算の結果は、小数第 2 位まで出してください。）",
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
					NaturalLanguageQuestion string `json:"naturalLanguageQuestion"`
					SQLQuery                string `json:"sqlQuery"`
				} `json:"exampleQuery"`
				QueryParameterValues []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"queryParameterValues"`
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
// examples があれば、見本として一緒に送る。見本がそのまま流れたときは、その番号も返す（docs/adr/0075-adopted-queries.md）。
func (c *Client) Explore(ctx context.Context, question string, data chat.DataPeriod, examples []usage.AdoptedQuery) (chat.Explored, error) {
	messages, err := c.send(ctx, prompt(question, data), data, examples)
	if err != nil {
		return chat.Explored{}, err
	}
	var found *chat.Explored
	var failed error
	sql := ""           // いちばん新しい SQL。見本がそのまま流れたときは、見本の SQL
	example := int64(0) // その SQL の、見本の番号。AI が書いた SQL なら 0
	for _, one := range messages {
		for _, f := range []*failure{one.Error, one.SystemMessage.Error} {
			if f != nil {
				failed = f
			}
		}
		content := one.SystemMessage.Data
		if content.GeneratedSQL != "" {
			sql, example = content.GeneratedSQL, 0
		}
		if matched := content.MatchedQuery; matched != nil {
			sql, example = matched.ExampleQuery.SQLQuery, 0
			for _, one := range examples {
				if one.SQL == sql && one.Question == matched.ExampleQuery.NaturalLanguageQuestion {
					example = one.ID
				}
			}
			for _, parameter := range matched.QueryParameterValues { // 画面に出す SQL は、使った期間を入れた形にする
				if _, err := time.Parse(time.DateOnly, parameter.Value); err == nil {
					sql = strings.ReplaceAll(sql, "@"+parameter.Name, "DATE '"+parameter.Value+"'")
				}
			}
		}
		if content.Result == nil {
			continue
		}
		table := chat.Explored{SQL: sql, ExampleID: example}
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

// periodParameters は、見本の SQL の、期間を入れ替えられる欄。説明は、AI が質問から値を読み取るのに使う。
// 期間の指定が無いときの値は、決めないと「今月」を入れ、全期間のつもりの質問に違う数を「確かめ済み」で返す（docs/adr/0075-adopted-queries.md）。
func periodParameters(data chat.DataPeriod) []map[string]string {
	return []map[string]string{
		{"name": chat.ParameterStart, "dataType": "DATE", "description": "集計する期間の初めの日（YYYY-MM-DD）。質問に期間の指定が無ければ、データの初めの日 " + data.First.Format(time.DateOnly)},
		{"name": chat.ParameterEnd, "dataType": "DATE", "description": "集計する期間の終わりの日（YYYY-MM-DD）。質問に期間の指定が無ければ、データの最終日 " + data.Last.Format(time.DateOnly)},
	}
}

// withExamples は、エージェントの設定（指示と表の一覧）を読み、examples を見本に足したものを返す。
// 設定の正本は Terraform（ops/terraform/data_agent.tf）で、ここでは書き換えない。
func (c *Client) withExamples(ctx context.Context, data chat.DataPeriod, examples []usage.AdoptedQuery) (map[string]any, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.settings, nil)
	if err != nil {
		return nil, err
	}
	var agent struct {
		DataAnalyticsAgent struct {
			PublishedContext map[string]any `json:"publishedContext"`
		} `json:"dataAnalyticsAgent"`
	}
	if err := c.call(request, &agent); err != nil {
		return nil, err
	}
	found := agent.DataAnalyticsAgent.PublishedContext
	if found == nil {
		return nil, errors.New("調べる AI の設定が、空です")
	}
	queries, _ := found["exampleQueries"].([]any)
	for _, example := range examples {
		queries = append(queries, map[string]any{"naturalLanguageQuestion": example.Question, "sqlQuery": example.SQL, "parameters": periodParameters(data)})
	}
	found["exampleQueries"] = queries
	return found, nil
}

func (c *Client) send(ctx context.Context, text string, data chat.DataPeriod, examples []usage.AdoptedQuery) ([]message, error) {
	content := map[string]any{"messages": []any{map[string]any{"userMessage": map[string]any{"text": text}}}}
	if len(examples) == 0 {
		content["dataAgentContext"] = map[string]any{"dataAgent": c.agent}
	} else { // 見本は、エージェントの名前と一緒には送れないので、設定ごと送る
		inline, err := c.withExamples(ctx, data, examples)
		if err != nil {
			return nil, err
		}
		content["inlineContext"] = inline
	}
	body, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	var messages []message
	if err := c.call(request, &messages); err != nil {
		return nil, err
	}
	return messages, nil
}

// call は、request を送り、返事の JSON を answer に読む。
func (c *Client) call(request *http.Request, answer any) error {
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("調べる AI を呼べません: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	reader := io.LimitReader(response.Body, maxAnswer)
	if response.StatusCode != http.StatusOK {
		head, _ := io.ReadAll(io.LimitReader(reader, 500))
		return fmt.Errorf("調べる AI の失敗: HTTP %d %s", response.StatusCode, head)
	}
	decoder := json.NewDecoder(reader)
	decoder.UseNumber() // 大きい数を、丸めずに文字にする
	if err := decoder.Decode(answer); err != nil {
		return fmt.Errorf("調べる AI の返事を読めません: %w", err)
	}
	return nil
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
