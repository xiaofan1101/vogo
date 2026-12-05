// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantMemberNotice is the golang structure of table tenant_member_notice for DAO operations like Where/Data.
type TenantMemberNotice struct {
	g.Meta        `orm:"table:tenant_member_notice, do:true"`
	Id            any         //
	TenantId      any         //
	Title         any         //
	Content       any         //
	TextParams    *gjson.Json // 系统消息（source_kind 为 system）标题和正文共用的参数：这类消息的 title、content 存翻译编码，读出时按查看人的语言渲染；商家发布的通知是用户填写的内容，不用这一列
	SourceKind    any         // 消息来源：announcement 是商家发布的通知（用户填写的内容），system 是系统写的安全提醒等（title、content 存翻译编码）
	TargetType    any         //
	TargetIds     *gjson.Json //
	Status        any         //
	PublishedAt   *gtime.Time //
	Sort          any         //
	Remark        any         //
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	DeletedAt     *gtime.Time //
	DeleteBatchId any         // 所属主记录删除批次；独立删除为空
}
