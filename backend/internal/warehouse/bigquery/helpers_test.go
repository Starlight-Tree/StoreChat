package bigquery_test

const (
	project = "test-project"
	dataset = "storechat_raw"
)

// tableRequest は、表を作る依頼。
type tableRequest struct {
	TableReference struct {
		DatasetID string `json:"datasetId"`
		TableID   string `json:"tableId"`
	} `json:"tableReference"`
	TimePartitioning struct {
		Type  string `json:"type"`
		Field string `json:"field"`
	} `json:"timePartitioning"`
	Schema struct {
		Fields []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"fields"`
	} `json:"schema"`
}
