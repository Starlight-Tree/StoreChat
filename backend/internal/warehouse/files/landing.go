// Package files は、手元のフォルダの置き場を読む。型と規則は、親の warehouse にある。
package files

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"storechat/internal/warehouse"
)

// Landing は、手元のフォルダの置き場。
type Landing struct{ root string }

var _ warehouse.Landing = (*Landing)(nil)

// NewLanding は、root の下を置き場として読む。
func NewLanding(root string) *Landing { return &Landing{root: root} }

// Months は、表の、置き場にある月を、昇順に返す。表のフォルダが無ければ、何もない。
func (l *Landing) Months(_ context.Context, table warehouse.Table) ([]warehouse.Month, error) {
	entries, err := os.ReadDir(filepath.Join(l.root, string(table.System), table.Name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return warehouse.LandedMonths(table, names)
}

// Manifest は、表のその月の送り状を読む。
func (l *Landing) Manifest(_ context.Context, table warehouse.Table, month warehouse.Month) (warehouse.Manifest, error) {
	name := warehouse.ManifestName(l.Location(table, month))
	content, err := os.ReadFile(name)
	if err != nil {
		return warehouse.Manifest{}, fmt.Errorf("送り状を読めません: %w", err)
	}
	return warehouse.ParseManifest(content)
}

// Location は、表のその月のデータのファイルの、フォルダの中の場所。
func (l *Landing) Location(table warehouse.Table, month warehouse.Month) string {
	return filepath.Join(l.root, filepath.FromSlash(table.File(month)))
}
