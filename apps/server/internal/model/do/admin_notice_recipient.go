// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminNoticeRecipient is the golang structure of table admin_notice_recipient for DAO operations like Where/Data.
type AdminNoticeRecipient struct {
	g.Meta        `orm:"table:admin_notice_recipient, do:true"`
	Id            any         //
	TenantId      any         //
	NoticeId      any         //
	UserId        any         //
	IsRead        any         //
	ReadAt        *gtime.Time //
	DismissedAt   *gtime.Time //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeletedBy     any         // 删除人
	DeleteBatchId any         // 所属主记录删除批次；独立删除为空
}
