package v1

// Item 一次存储迁移的进度；源对象保留。status 为 running、done 或 stopped，
// lastError 是最近一次失败或停止的原因
type Item struct {
	Id             int64  `json:"id,string"`
	SourceConfigId int64  `json:"sourceConfigId,string"`
	TargetConfigId int64  `json:"targetConfigId,string"`
	Status         string `json:"status"`
	TotalCount     int    `json:"totalCount"`
	MigratedCount  int    `json:"migratedCount"`
	FailedCount    int    `json:"failedCount"`
	LastError      string `json:"lastError"`
	CreatedAt      string `json:"createdAt"`
	FinishedAt     string `json:"finishedAt"`
}
