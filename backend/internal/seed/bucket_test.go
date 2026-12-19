package seed_test

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"

	"storechat/internal/seed"
	"storechat/internal/warehouse"
)

// fakeStorage は、Cloud Storage の代わりの偽のサーバー。受け取ったオブジェクトを覚える。
type fakeStorage struct {
	t      *testing.T
	reject bool // 置く依頼を断る

	mu      sync.Mutex
	objects map[string]string // 名前 -> 中身
	buckets map[string]bool   // 置かれたバケット
}

func (f *fakeStorage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const prefix, suffix = "/upload/storage/v1/b/", "/o"
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, prefix) || r.URL.Query().Get("uploadType") != "multipart" {
		f.t.Errorf("知らない依頼です: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if f.reject {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		f.t.Error(err)
		return
	}
	parts := multipart.NewReader(r.Body, params["boundary"])
	var object struct {
		Name string `json:"name"`
	}
	metadata, err := parts.NextPart()
	if err != nil {
		f.t.Error(err)
		return
	}
	if err := json.NewDecoder(metadata).Decode(&object); err != nil {
		f.t.Error(err)
		return
	}
	body, err := parts.NextPart()
	if err != nil {
		f.t.Error(err)
		return
	}
	content, err := io.ReadAll(body)
	if err != nil {
		f.t.Error(err)
		return
	}
	bucket := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, prefix), suffix)

	f.mu.Lock()
	f.objects[object.Name] = string(content)
	f.buckets[bucket] = true
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"bucket": bucket, "name": object.Name})
}

func newFakeStorage(t *testing.T) (*fakeStorage, *storage.Client) {
	t.Helper()
	fake := &fakeStorage{t: t, objects: map[string]string{}, buckets: map[string]bool{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := storage.NewClient(context.Background(),
		option.WithEndpoint(server.URL+"/storage/v1/"), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return fake, client
}

// T-311
func TestBucketPutsSourceFilesUnderTheSameNames(t *testing.T) {
	want := writeSources(t, short(), warehouse.SystemPOS)

	for _, c := range []struct{ prefix, under string }{{"", ""}, {"landing/1", "landing/1/"}} {
		fake, client := newFakeStorage(t)
		bucket := seed.NewBucket(client, "test-bucket", c.prefix)
		if err := seed.WriteSources(context.Background(), bucket, short(), []warehouse.System{warehouse.SystemPOS}); err != nil {
			t.Fatal(err)
		}
		if len(fake.buckets) != 1 || !fake.buckets["test-bucket"] {
			t.Errorf("置かれたバケット: %v", fake.buckets)
		}
		if len(fake.objects) != len(want.files) {
			t.Errorf("prefix %q: %d 個（欲しいのは %d 個）", c.prefix, len(fake.objects), len(want.files))
		}
		for name, content := range want.files {
			if got, ok := fake.objects[c.under+name]; !ok || got != string(content) {
				t.Errorf("prefix %q: %s がないか、中身が違います", c.prefix, c.under+name)
			}
		}
	}
}

// T-311: 置けなければ、失敗にする
func TestBucketFailsWhenItCannotPut(t *testing.T) {
	fake, client := newFakeStorage(t)
	fake.reject = true
	err := seed.NewBucket(client, "test-bucket", "").Put(context.Background(), "pos/stores/all.csv", []byte("x\n"))
	if err == nil {
		t.Fatal("断られたのに、成功になりました")
	}
}
