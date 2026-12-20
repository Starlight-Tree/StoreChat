package datastream_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	api "google.golang.org/api/datastream/v1"
	"google.golang.org/api/option"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/datastream"
)

const stream = "projects/test-project/locations/asia-northeast1/streams/s1"

var _ warehouse.Stream = (*datastream.Client)(nil)

// fakeStream は、状態を順に返す偽の Datastream。busy 回目までの変更は、409 で断る。
type fakeStream struct {
	mu      sync.Mutex
	states  []string // 状態を聞かれるたびに、前から 1 つずつ返す。最後の 1 つは残る
	busy    int
	changes []string // 受けた変更（新しい状態）
}

func client(t *testing.T, fake *fakeStream) *datastream.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/"+stream:
			state := fake.states[0]
			if len(fake.states) > 1 {
				fake.states = fake.states[1:]
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": stream, "state": state})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/"+stream && r.URL.Query().Get("updateMask") == "state":
			var body struct{ State string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			fake.changes = append(fake.changes, body.State)
			if len(fake.changes) <= fake.busy {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":{"code":409,"status":"ABORTED","message":"being created"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "operations/1"})
		default:
			t.Errorf("想定していない依頼: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	service, err := api.NewService(context.Background(), option.WithEndpoint(server.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	c := datastream.New(service, stream)
	c.PollEvery, c.Limit = time.Millisecond, time.Second
	return c
}

// T-357: 状態を変えて、その状態になるまで待つ
func TestResumeAndPauseWaitForTheState(t *testing.T) {
	fake := &fakeStream{states: []string{"PAUSED", "STARTING", "RUNNING", "RUNNING", "DRAINING", "PAUSED"}}
	c := client(t, fake)
	if err := c.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.Pause(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(fake.changes, []string{"RUNNING", "PAUSED"}) {
		t.Errorf("送った変更: %v", fake.changes)
	}
}

// T-357: すでにその状態なら、何もしない。始まっていないストリームは、停止済みとして扱う
func TestPauseDoesNothingWhenAlreadyStopped(t *testing.T) {
	for _, state := range []string{"PAUSED", "NOT_STARTED"} {
		fake := &fakeStream{states: []string{state}}
		if err := client(t, fake).Pause(context.Background()); err != nil {
			t.Errorf("%s: %v", state, err)
		}
		if len(fake.changes) != 0 {
			t.Errorf("%s: 変更を送りました: %v", state, fake.changes)
		}
	}
}

// T-357: 「操作の途中」（409）は、間を空けてやり直す
func TestResumeRetriesWhileBusy(t *testing.T) {
	fake := &fakeStream{states: []string{"NOT_STARTED", "RUNNING"}, busy: 2}
	if err := client(t, fake).Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(fake.changes) != 3 {
		t.Errorf("送った回数: %d（期待は 3）", len(fake.changes))
	}
}

// T-357: 失敗の状態になったら、すぐ失敗にする。上限の時間を過ぎても変わらなければ、失敗にする
func TestResumeFails(t *testing.T) {
	for _, c := range []struct{ state, want string }{
		{"FAILED_PERMANENTLY", "FAILED_PERMANENTLY"},
		{"STARTING", "STARTING"},
	} {
		fake := &fakeStream{states: []string{"PAUSED", c.state}}
		client := client(t, fake)
		client.Limit = 30 * time.Millisecond
		err := client.Resume(context.Background())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.state, err)
		}
	}
}
