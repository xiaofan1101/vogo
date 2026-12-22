// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberNoticeRecipient is the golang structure of table tenant_member_notice_recipient for DAO operations like Where/Data.
type TenantMemberNoticeRecipient struct {
	g.Meta        `orm:"table:tenant_member_notice_recipient, do:true"`
	Id            any         //
	TenantId      any         //
	NoticeId      any         //
	MemberId      any         //
	IsRead        any         //
	ReadAt        *gtime.Time //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeleteBatchId any         // 所属主记录删除批次；独立删除为空
}
