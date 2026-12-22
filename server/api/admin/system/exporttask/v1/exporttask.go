package v1

type Item struct {
	Id         int64          `json:"id,string"`
	ExportType string         `json:"exportType"`
	Query      map[string]any `json:"query"`
	Status     string         `json:"status"`
	Progress   int            `json:"progress"`
	RowCount   int            `json:"rowCount"`
	FileName   string         `json:"fileName"`
	FileSize   int64          `json:"fileSize"`
	Error      string         `json:"error"`
	ExpiresAt  string         `json:"expiresAt"`
	StartedAt  string         `json:"startedAt"`
	FinishedAt string         `json:"finishedAt"`
	CreatedBy  int64          `json:"createdBy,string"`
	// CreatedByName 是提交人，审计视图下用于区分不同用户的任务。
	CreatedByName string `json:"createdByName"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}
