package v1

// Item 会员资料恢复任务：要处理、已处理、改回了的会员数和跳过的项数（整个会员跳过算一项，会员的一列跳过算一项）。
type Item struct {
	Id             string `json:"id"`
	TenantId       string `json:"tenantId"`
	BackupId       string `json:"backupId"`
	Scope          string `json:"scope"`
	Status         string `json:"status"`
	MemberCount    int    `json:"memberCount"`
	TotalCount     int    `json:"totalCount"`
	ProcessedCount int    `json:"processedCount"`
	RestoredCount  int    `json:"restoredCount"`
	SkippedCount   int    `json:"skippedCount"`
	Attempts       int    `json:"attempts"`
	Error          string `json:"error"`
	CreatedBy      int64  `json:"createdBy,string"`
	CreatedByName  string `json:"createdByName"`
	CreatedAt      string `json:"createdAt"`
	StartedAt      string `json:"startedAt"`
	FinishedAt     string `json:"finishedAt"`
}

// Skip 跳过明细：整个会员跳过时 column 为空；column 是会员表的列名。
type Skip struct {
	MemberId string `json:"memberId"`
	Column   string `json:"column"`
	Reason   string `json:"reason"`
}
