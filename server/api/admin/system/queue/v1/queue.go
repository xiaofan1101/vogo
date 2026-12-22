package v1

type OverviewItem struct {
	Queue                string `json:"queue"`
	Total                int    `json:"total"`
	Pending              int    `json:"pending"`
	Processing           int    `json:"processing"`
	Failed               int    `json:"failed"`
	OldestPendingSeconds int64  `json:"oldestPendingSeconds"`
	LatestError          string `json:"latestError"`
}

type Item struct {
	Queue      string `json:"queue"`
	Id         int64  `json:"id,string"`
	Subject    string `json:"subject"`
	Status     string `json:"status"`
	RetryCount int    `json:"retryCount"`
	Error      string `json:"error"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	CanRetry   bool   `json:"canRetry"`
	CanCancel  bool   `json:"canCancel"`
}
