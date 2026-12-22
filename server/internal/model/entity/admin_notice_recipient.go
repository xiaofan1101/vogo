// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminNoticeRecipient is the golang structure for table admin_notice_recipient.
type AdminNoticeRecipient struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	NoticeId      int64       `json:"notice_id"       orm:"notice_id"       description:""`
	UserId        int64       `json:"user_id"         orm:"user_id"         description:""`
	IsRead        bool        `json:"is_read"         orm:"is_read"         description:""`
	ReadAt        *gtime.Time `json:"read_at"         orm:"read_at"         description:""`
	DismissedAt   *gtime.Time `json:"dismissed_at"    orm:"dismissed_at"    description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:"删除人"`
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"所属主记录删除批次；独立删除为空"`
}
