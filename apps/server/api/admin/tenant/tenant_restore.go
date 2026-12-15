package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantRestoreListReq 一份备份的恢复回原租户任务列表请求
type TenantRestoreListReq struct {
	g.Meta   `path:"/restore/list" method:"get" tags:"租户备份" summary:"获取恢复任务列表"`
	BackupId string `json:"backupId" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// TenantRestoreItem 恢复回原租户任务：状态 queued 排队（含失败后等待重试）、running 恢复中、success 成功、failed 失败。
type TenantRestoreItem struct {
	Id       string `json:"id"`
	TenantId string `json:"tenantId"`
	BackupId string `json:"backupId"`
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
	// Error 是失败或等待重试的原因，已按请求语言翻译。
	Error string `json:"error"`
	// RenamedAdmins 是恢复后账号名撞上、换了名字的管理员，成功后才有。
	RenamedAdmins []TenantRestoreRenamedAdmin `json:"renamedAdmins"`
	CreatedBy     int64                       `json:"createdBy,string"`
	CreatedByName string                      `json:"createdByName"`
	CreatedAt     string                      `json:"createdAt"`
	StartedAt     string                      `json:"startedAt"`
	FinishedAt    string                      `json:"finishedAt"`
	// NextAttemptAt 是排队中的任务下一次开始的时间。
	NextAttemptAt string `json:"nextAttemptAt"`
}

// TenantRestoreRenamedAdmin 恢复后换了账号名的管理员：编号、原账号名、新账号名。
type TenantRestoreRenamedAdmin struct {
	Id   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

// TenantRestoreListRes 恢复任务列表响应
type TenantRestoreListRes struct {
	Items []TenantRestoreItem `json:"items"`
	Total int                 `json:"total"`
}
