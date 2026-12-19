// Package gcs は、Cloud Storage の置き場を読む。型と規則は、親の warehouse にある。
package gcs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"

	"storechat/internal/warehouse"
)

// Landing は、Cloud Storage のバケットの置き場。
type Landing struct {
	client *storage.Client
	bucket string
}

var _ warehouse.Landing = (*Landing)(nil)

// NewLanding は、bucket を置き場として読む。
func NewLanding(client *storage.Client, bucket string) *Landing {
	return &Landing{client: client, bucket: bucket}
}

// Months は、表の、置き場にある月を、昇順に返す。
func (l *Landing) Months(ctx context.Context, table warehouse.Table) ([]warehouse.Month, error) {
	prefix := string(table.System) + "/" + table.Name + "/"
	objects := l.client.Bucket(l.bucket).Objects(ctx, &storage.Query{Prefix: prefix})
	var names []string
	for {
		attrs, err := objects.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("置き場の一覧を読めません: %w", err)
		}
		names = append(names, strings.TrimPrefix(attrs.Name, prefix))
	}
	return warehouse.LandedMonths(table, names)
}

// Manifest は、表のその月の送り状を読む。
func (l *Landing) Manifest(ctx context.Context, table warehouse.Table, month warehouse.Month) (warehouse.Manifest, error) {
	name := warehouse.ManifestName(table.File(month))
	reader, err := l.client.Bucket(l.bucket).Object(name).NewReader(ctx)
	if err != nil {
		return warehouse.Manifest{}, fmt.Errorf("送り状 %s を読めません: %w", name, err)
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	if err != nil {
		return warehouse.Manifest{}, fmt.Errorf("送り状 %s を読めません: %w", name, err)
	}
	return warehouse.ParseManifest(content)
}

// Location は、表のその月のデータのファイルの gs:// の場所（BigQuery の load job に渡す）。
func (l *Landing) Location(table warehouse.Table, month warehouse.Month) string {
	return "gs://" + l.bucket + "/" + table.File(month)
}

var _ warehouse.LandingWriter = (*Landing)(nil)

// Put は、name のオブジェクトを置く（同じ名前は置き換える）。途中で失敗したら、置かない。
func (l *Landing) Put(ctx context.Context, name string, content []byte) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // 書くのに失敗したら、置くのを取りやめる
	writer := l.client.Bucket(l.bucket).Object(name).NewWriter(ctx)
	if _, err := writer.Write(content); err != nil {
		return fmt.Errorf("%s を置けません: %w", name, err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("%s を置けません: %w", name, err)
	}
	return nil
}
