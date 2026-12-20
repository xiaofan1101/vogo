package v1

// Item 数据导出记录
type Item struct {
	Id string `json:"id"`
	// Status 为 queued/running/success/failed/expired；成功但已过保留期的记录也返回 expired。
	Status        string `json:"status"`
	Size          int64  `json:"size"`
	Error         string `json:"error"`
	CreatedBy     int64  `json:"createdBy,string"`
	CreatedByName string `json:"createdByName"`
	CreatedAt     string `json:"createdAt"`
	FinishedAt    string `json:"finishedAt"`
	ExpiresAt     string `json:"expiresAt"`
	// Downloadable 表示当前可以下载：已成功且未过保留期。
	Downloadable bool `json:"downloadable"`
}
