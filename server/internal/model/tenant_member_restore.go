package model

import "github.com/gogf/gf/v2/os/gtime"

// TenantMemberRestoreCreateInput 是发起从备份恢复会员资料：Scope 为 members 时恢复 MemberIds 指定的会员，为 changed 时恢复
// 备份里有、资料和现在不同的全部会员。
type TenantMemberRestoreCreateInput struct {
	BackupId  string
	Scope     string
	MemberIds []string
}

type TenantMemberRestoreCreateOutput struct {
	Id string
}

type TenantMemberRestoreListInput struct {
	BackupId string
	Page     int
	PageSize int
}

// TenantMemberRestoreItem 是一个会员资料恢复任务的进度：要处理、已处理、改回了的会员数和跳过的项数。
type TenantMemberRestoreItem struct {
	Id             string      `json:"id"`
	TenantId       string      `json:"tenant_id"`
	BackupId       string      `json:"backup_id"`
	Scope          string      `json:"scope"`
	Status         string      `json:"status"`
	MemberCount    int         `json:"member_count"`
	TotalCount     int         `json:"total_count"`
	ProcessedCount int         `json:"processed_count"`
	RestoredCount  int         `json:"restored_count"`
	SkippedCount   int         `json:"skipped_count"`
	Attempts       int         `json:"attempts"`
	Error          string      `json:"error"`
	CreatedBy      int64       `json:"created_by"`
	CreatedByName  string      `json:"created_by_name"`
	CreatedAt      *gtime.Time `json:"created_at"`
	StartedAt      *gtime.Time `json:"started_at"`
	FinishedAt     *gtime.Time `json:"finished_at"`
}

type TenantMemberRestoreListOutput struct {
	Items []TenantMemberRestoreItem
	Total int
}

// TenantMemberRestoreSkip 是一条跳过明细：整个会员跳过时 Column 为空；Reason 已按查看人的语言渲染。
type TenantMemberRestoreSkip struct {
	MemberId string
	Column   string
	Reason   string
}

type TenantMemberRestoreDetailOutput struct {
	TenantMemberRestoreItem
	MemberIds []string
	Skips     []TenantMemberRestoreSkip
}
