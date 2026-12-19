package seed

import (
	"context"
	"os"
	"path/filepath"
)

// Dir は、手元のフォルダに置く FileStore。
type Dir struct{ root string }

// NewDir は、root の下に置く。
func NewDir(root string) *Dir { return &Dir{root: root} }

// Put は、作業用のファイルに書いてから、名前を変えて置く。途中で失敗しても、書きかけのファイルは残らない。
func (d *Dir) Put(_ context.Context, name string, content []byte) error {
	path := filepath.Join(d.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	work, err := os.CreateTemp(filepath.Dir(path), ".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(work.Name()) // 名前を変えた後は、何もしない

	_, err = work.Write(content)
	if closeErr := work.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(work.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(work.Name(), path)
}
