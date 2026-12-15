package tenant

import "github.com/gogf/gf/v2/frame/g"

// TenantMemberRestoreCreateReq 从备份恢复会员资料：把指定会员（scope=members），或备份里有、资料和现在不同的全部会员
// （scope=changed）的资料列改回备份里的值，由后台任务分批执行。
type TenantMemberRestoreCreateReq struct {
	g.Meta    `path:"/member-restore/create" method:"post" tags:"租户备份" summary:"从备份恢复会员资料" transaction:"service"`
	BackupId  string   `json:"backupId" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
	Scope     string   `json:"scope" v:"required|in:members,changed#backup.member_restore_scope_invalid|backup.member_restore_scope_invalid" dc:"members 指定会员；changed 备份里有、资料和现在不同的全部会员"`
	MemberIds []string `json:"memberIds" v:"max-length:1000|foreach|max-length:20#backup.member_restore_member_ids_too_many||backup.member_restore_member_id_invalid" dc:"scope=members 时的会员编号，最多 1000 个"`
}

// TenantMemberRestoreCreateRes 发起从备份恢复会员资料响应
type TenantMemberRestoreCreateRes struct {
	Id string `json:"id"`
}

// TenantMemberRestoreListReq 一份备份的会员资料恢复任务列表请求
type TenantMemberRestoreListReq struct {
	g.Meta   `path:"/member-restore/list" method:"get" tags:"租户备份" summary:"获取会员资料恢复任务列表"`
	BackupId string `json:"backupId" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
	Page     int    `json:"page" d:"1" v:"min:1#common.page_invalid"`
	PageSize int    `json:"pageSize" d:"10" v:"min:1|max:100#common.page_size_too_small|common.page_size_max_100"`
}

// TenantMemberRestoreItem 会员资料恢复任务：要处理、已处理、改回了的会员数和跳过的项数（整个会员跳过算一项，会员的一列跳过算一项）。
type TenantMemberRestoreItem struct {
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

// TenantMemberRestoreListRes 会员资料恢复任务列表响应
type TenantMemberRestoreListRes struct {
	Items []TenantMemberRestoreItem `json:"items"`
	Total int                       `json:"total"`
}

// TenantMemberRestoreDetailReq 会员资料恢复任务详情请求
type TenantMemberRestoreDetailReq struct {
	g.Meta `path:"/member-restore/detail" method:"get" tags:"租户备份" summary:"获取会员资料恢复任务详情"`
	Id     string `json:"id" v:"required|max-length:32#backup.member_restore_id_required|backup.member_restore_id_too_long"`
}

// TenantMemberRestoreSkip 跳过明细：整个会员跳过时 column 为空；column 是会员表的列名。
type TenantMemberRestoreSkip struct {
	MemberId string `json:"memberId"`
	Column   string `json:"column"`
	Reason   string `json:"reason"`
}

// TenantMemberRestoreDetailRes 会员资料恢复任务详情响应：进度、指定的会员和跳过明细（最多前 1000 条）。
type TenantMemberRestoreDetailRes struct {
	TenantMemberRestoreItem
	MemberIds []string                  `json:"memberIds"`
	Skips     []TenantMemberRestoreSkip `json:"skips"`
}
