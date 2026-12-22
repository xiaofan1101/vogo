package model

import "github.com/gogf/gf/v2/os/gtime"

type TenantRestoreListInput struct {
	BackupId string
	Page     int
	PageSize int
}

// TenantRestoreItem 是一个恢复回原租户任务的状态和结果。
type TenantRestoreItem struct {
	Id            string      `json:"id"`
	TenantId      string      `json:"tenant_id"`
	BackupId      string      `json:"backup_id"`
	Status        string      `json:"status"`
	Attempts      int         `json:"attempts"`
	Error         string      `json:"error"`
	TextParams    string      `json:"text_params"`
	RenamedAdmins string      `json:"renamed_admins"`
	CreatedBy     int64       `json:"created_by"`
	CreatedByName string      `json:"created_by_name"`
	CreatedAt     *gtime.Time `json:"created_at"`
	StartedAt     *gtime.Time `json:"started_at"`
	FinishedAt    *gtime.Time `json:"finished_at"`
	NextAttemptAt *gtime.Time `json:"next_attempt_at"`
	// Renamed 是从 RenamedAdmins 解出的换了账号名的管理员。
	Renamed []TenantRestoreRenamedAdmin `json:"-"`
}

// TenantRestoreRenamedAdmin 是恢复后换了账号名的管理员。
type TenantRestoreRenamedAdmin struct {
	Id   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

type TenantRestoreListOutput struct {
	Items []TenantRestoreItem
	Total int
}
