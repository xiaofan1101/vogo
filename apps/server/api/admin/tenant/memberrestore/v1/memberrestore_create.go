package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CreateReq 从备份恢复会员资料：把指定会员（scope=members），或备份里有、资料和现在不同的全部会员
// （scope=changed）的资料列改回备份里的值，由后台任务分批执行。
type CreateReq struct {
	g.Meta    `path:"/member-restore/create" method:"post" tags:"租户备份" summary:"从备份恢复会员资料" transaction:"service"`
	BackupId  string   `json:"backupId" v:"required|max-length:32#backup.id_required|backup.id_too_long"`
	Scope     string   `json:"scope" v:"required|in:members,changed#backup.member_restore_scope_invalid|backup.member_restore_scope_invalid" dc:"members 指定会员；changed 备份里有、资料和现在不同的全部会员"`
	MemberIds []string `json:"memberIds" v:"max-length:1000|foreach|max-length:20#backup.member_restore_member_ids_too_many||backup.member_restore_member_id_invalid" dc:"scope=members 时的会员编号，最多 1000 个"`
}

// CreateRes 发起从备份恢复会员资料响应
type CreateRes struct {
	Id string `json:"id"`
}
