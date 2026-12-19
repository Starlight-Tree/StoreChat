package seed

import (
	"context"
	"path"

	"cloud.google.com/go/storage"
)

// Bucket は、Cloud Storage のバケットに置く FileStore。
type Bucket struct {
	bucket *storage.BucketHandle
	prefix string // バケットの中のフォルダ。空なら、バケットの直下
}

// NewBucket は、name のバケットの、prefix の下に置く。
func NewBucket(client *storage.Client, name, prefix string) *Bucket {
	return &Bucket{bucket: client.Bucket(name), prefix: prefix}
}

// Put は、同じ名前のオブジェクトを置き換える。途中で失敗したら、置かない。
func (b *Bucket) Put(ctx context.Context, name string, content []byte) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // 書くのに失敗したら、置くのを取りやめる

	writer := b.bucket.Object(path.Join(b.prefix, name)).NewWriter(ctx)
	if _, err := writer.Write(content); err != nil {
		return err
	}
	return writer.Close()
}
