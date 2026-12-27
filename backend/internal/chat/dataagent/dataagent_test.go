package dataagent_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/api/option"

	"storechat/internal/chat"
	"storechat/internal/chat/dataagent"
)

const agent = "projects/test-project/locations/asia-northeast1/dataAgents/storechat"

var _ chat.Explorer = (*dataagent.Client)(nil)

var data = chat.DataPeriod{
	First: time.Date(2023, 12, 1, 0, 0, 0, 0, time.UTC),
	Last:  time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
}

// ask は、決まった返事をする偽の API に質問する。送った本文も返す。
func ask(t *testing.T, status int, answer string) (found chat.Explored, sent map[string]any, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/projects/test-project/locations/asia-northeast1:chat" {
			t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	client, err := dataagent.New(context.Background(), agent, option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	found, err = client.Explore(context.Background(), "立地ごとの客単価は？", data)
	return found, sent, err
}

// 2026-12-24 に本物が返した形（考えている途中の文、答えの文、SQL、表、次の質問の案）
const twoTables = `[
 {"systemMessage":{"text":{"parts":["Running a query","SELECT 0"],"textType":"THOUGHT"}}},
 {"systemMessage":{"text":{"parts":["駅前は 999 円です。"],"textType":"FINAL_RESPONSE"}}},
 {"systemMessage":{"data":{"query":{"datasources":[]}}}},
 {"systemMessage":{"data":{"generatedSql":"SELECT 1"}}},
 {"systemMessage":{"data":{"bigQueryJob":{"projectId":"test-project","jobId":"job_1"}}}},
 {"systemMessage":{"data":{"result":{"data":[{"a":1}],"schema":{"fields":[{"name":"a","type":"INTEGER"}]}}}}},
 {"systemMessage":{"data":{"generatedSql":"SELECT 2"}}},
 {"systemMessage":{"data":{"result":{"name":"spend","data":[
   {"客単価":1312.7,"period_start":"2026-11-01","立地":"station","特売":true,"売上":18050911},
   {"立地":"suburb","period_start":"2026-11-01","客単価":null,"特売":false,"売上":0}],
  "schema":{"fields":[{"name":"period_start","type":"DATE","mode":"NULLABLE"},{"name":"立地","type":"STRING"},
   {"name":"客単価","type":"FLOAT"},{"name":"特売","type":"BOOLEAN"},{"name":"売上","type":"NUMERIC"}]}}}}},
 {"systemMessage":{"text":{"parts":["次は？"],"textType":"FOLLOWUP_QUESTIONS"}}}
]`

// T-575: 質問の文に、データの最終日と列の名前の指示を足して送る。返事からは、最後の表と、その SQL を読む
func TestTheLastTableAndItsSQLAreRead(t *testing.T) {
	found, sent, err := ask(t, http.StatusOK, twoTables)
	if err != nil {
		t.Fatal(err)
	}
	want := chat.Explored{
		SQL: "SELECT 2",
		Columns: []chat.ExploredColumn{{Name: "period_start", Kind: chat.TextColumn}, {Name: "立地", Kind: chat.TextColumn},
			{Name: "客単価", Kind: chat.NumberColumn}, {Name: "特売", Kind: chat.BooleanColumn}, {Name: "売上", Kind: chat.NumberColumn}},
		Rows: [][]string{{"2026-11-01", "station", "1312.7", "true", "18050911"}, {"2026-11-01", "suburb", "", "false", "0"}},
	}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("得た: %+v\n期待: %+v", found, want)
	}

	text := sent["messages"].([]any)[0].(map[string]any)["userMessage"].(map[string]any)["text"].(string)
	if !strings.HasPrefix(text, "立地ごとの客単価は？\n") || !strings.Contains(text, "2026-11-30") || !strings.Contains(text, "日本語") {
		t.Errorf("送った文: %q", text)
	}
	if got := sent["dataAgentContext"].(map[string]any)["dataAgent"]; got != agent {
		t.Errorf("エージェントの名前: %v", got)
	}
}

// T-575: 見本の SQL がそのまま流れると、返事に generatedSql が無く、使った見本が付く
func TestTheSQLOfTheMatchedExampleIsRead(t *testing.T) {
	found, _, err := ask(t, http.StatusOK, `[
	 {"systemMessage":{"data":{"matchedQuery":{"exampleQuery":{"naturalLanguageQuestion":"欠品率は？","sqlQuery":"SELECT 3"}}}}},
	 {"systemMessage":{"data":{"result":{"data":[{"a":"x"}],"schema":{"fields":[{"name":"a","type":"STRING"}]}}}}}]`)
	if err != nil || found.SQL != "SELECT 3" || len(found.Rows) != 1 {
		t.Errorf("見本の SQL を読むはず: %+v %v", found, err)
	}
}

// T-572: 表が無い返事・途中の失敗・HTTP の失敗・読めない返事は、エラーにする。途中で失敗しても、表が返れば使う
func TestAnswersWithoutATableAreErrors(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		answer string
	}{
		"表が無い":     {http.StatusOK, `[{"systemMessage":{"text":{"parts":["データがありません。"],"textType":"FINAL_RESPONSE"}}}]`},
		"途中の失敗":    {http.StatusOK, `[{"systemMessage":{"error":{"text":"query failed"}}}]`},
		"返事の中のエラー": {http.StatusOK, `[{"error":{"code":429,"message":"quota"}}]`},
		"HTTP の失敗": {http.StatusForbidden, `{"error":{"code":403,"message":"denied"}}`},
		"読めない返事":   {http.StatusOK, `<html>`},
		"空の返事":     {http.StatusOK, `[]`},
	} {
		if found, _, err := ask(t, c.status, c.answer); err == nil {
			t.Errorf("%s: エラーのはず: %+v", name, found)
		}
	}
	found, _, err := ask(t, http.StatusOK, `[
	 {"systemMessage":{"error":{"text":"query failed"}}},
	 {"systemMessage":{"data":{"generatedSql":"SELECT 4"}}},
	 {"systemMessage":{"data":{"result":{"data":[{"a":"x"}],"schema":{"fields":[{"name":"a","type":"STRING"}]}}}}}]`)
	if err != nil || found.SQL != "SELECT 4" {
		t.Errorf("書き直して返った表は、使うはず: %+v %v", found, err)
	}
}

// roundTrip は、送った要求に、決めた返事を返す。
type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// T-583: 専用のサービスアカウントを指定すると、その人の短いトークンをもらって、調べる AI を呼ぶ。API 自身の権限では呼ばない
func TestTheAgentIsAskedAsItsOwnServiceAccount(t *testing.T) {
	const account = "storechat-explorer@test-project.iam.gserviceaccount.com"
	var asked, got string
	iam := &http.Client{Transport: roundTrip(func(r *http.Request) *http.Response {
		asked = r.URL.Host + r.URL.Path
		body := `{"accessToken":"explorer-token","expireTime":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}
	})}
	as, err := dataagent.As(context.Background(), account, option.WithHTTPClient(iam))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, twoTables)
	}))
	defer server.Close()
	client, err := dataagent.New(context.Background(), agent, option.WithEndpoint(server.URL), as)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Explore(context.Background(), "立地ごとの客単価は？", data); err != nil {
		t.Fatal(err)
	}
	if want := "iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/" + account + ":generateAccessToken"; asked != want {
		t.Errorf("トークンをもらった先: %q（期待 %q）", asked, want)
	}
	if got != "Bearer explorer-token" {
		t.Errorf("調べる AI に送った認証: %q", got)
	}
}

// 名前の形が違う設定では、起動しない
func TestAnInvalidAgentNameIsRefused(t *testing.T) {
	for _, name := range []string{"", "storechat", "projects/p/dataAgents/a", "projects/p/locations/asia-northeast1/dataAgents/", "projects/p/locations/a.example.com/dataAgents/x"} {
		if _, err := dataagent.New(context.Background(), name, option.WithoutAuthentication()); err == nil {
			t.Errorf("%q は断るはず", name)
		}
	}
}
