package analytics

// SetMaxRows は、テストで、結果の行の数の上限を小さくする（T-158。docs/adr/0024-result-row-limit.md）。
func SetMaxRows(s *Sales, n int) { s.maxRows = n }
