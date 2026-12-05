// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberNotice is the golang structure for table tenant_member_notice.
type TenantMemberNotice struct {
	Id            int64       `json:"id"              orm:"id"              description:""`
	TenantId      string      `json:"tenant_id"       orm:"tenant_id"       description:""`
	Title         string      `json:"title"           orm:"title"           description:""`
	Content       string      `json:"content"         orm:"content"         description:""`
	TextParams    *gjson.Json `json:"text_params"     orm:"text_params"     description:"系统消息（source_kind 为 system）标题和正文共用的参数：这类消息的 title、content 存翻译编码，读出时按查看人的语言渲染；商家发布的通知是用户填写的内容，不用这一列"`
	SourceKind    string      `json:"source_kind"     orm:"source_kind"     description:"消息来源：announcement 是商家发布的通知（用户填写的内容），system 是系统写的安全提醒等（title、content 存翻译编码）"`
	TargetType    string      `json:"target_type"     orm:"target_type"     description:""`
	TargetIds     *gjson.Json `json:"target_ids"      orm:"target_ids"      description:""`
	Status        int         `json:"status"          orm:"status"          description:""`
	PublishedAt   *gtime.Time `json:"published_at"    orm:"published_at"    description:""`
	Sort          int         `json:"sort"            orm:"sort"            description:""`
	Remark        string      `json:"remark"          orm:"remark"          description:""`
	CreatedBy     int64       `json:"created_by"      orm:"created_by"      description:""`
	UpdatedBy     int64       `json:"updated_by"      orm:"updated_by"      description:""`
	DeletedBy     int64       `json:"deleted_by"      orm:"deleted_by"      description:""`
	CreatedAt     *gtime.Time `json:"created_at"      orm:"created_at"      description:""`
	UpdatedAt     *gtime.Time `json:"updated_at"      orm:"updated_at"      description:""`
	DeletedAt     *gtime.Time `json:"deleted_at"      orm:"deleted_at"      description:""`
	DeleteBatchId int64       `json:"delete_batch_id" orm:"delete_batch_id" description:"所属主记录删除批次；独立删除为空"`
}
