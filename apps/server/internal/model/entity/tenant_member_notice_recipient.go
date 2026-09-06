// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberNoticeRecipient is the golang structure for table tenant_member_notice_recipient.
type TenantMemberNoticeRecipient struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	NoticeId      int64       `json:"notice_id"       orm:"notice_id"       description:""`
	MemberId      int64       `json:"member_id"       orm:"member_id"       description:""`
	IsRead        bool        `json:"is_read"         orm:"is_read"         description:""`
	ReadAt        *gtime.Time `json:"read_at"         orm:"read_at"         description:""`
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"所属主记录删除批次；独立删除为空"`
}
