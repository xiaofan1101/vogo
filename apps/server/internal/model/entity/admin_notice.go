// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminNotice is the golang structure for table admin_notice.
type AdminNotice struct {
	SourceKind       string      `json:"source_kind"       orm:"source_kind"       description:"通知来源分类：公告、系统提醒或任务告警"`
	SourceKey        string      `json:"source_key"        orm:"source_key"        description:"系统事件幂等标识，弱引用；允许源事件清理后失联"`
	DeliverySettings *gjson.Json `json:"delivery_settings" orm:"delivery_settings" description:"首次发布的渠道与短信模板变量配置；发布后修改不重复投递"`
	Id               int64       `json:"id"                orm:"id"                description:""`
	TenantId         string      `json:"tenant_id"         orm:"tenant_id"         description:""`
	Title            string      `json:"title"             orm:"title"             description:""`
	Content          string      `json:"content"           orm:"content"           description:""`
	TextParams       *gjson.Json `json:"text_params"       orm:"text_params"       description:"系统站内信（source_kind 为 system、task）标题和正文共用的参数：这两类的 title、content 存翻译编码，读出时按查看人的语言渲染；公告是用户填写的内容，不用这一列"`
	Type             int         `json:"type"              orm:"type"              description:"类型(1通知 2公告)"`
	Status           int         `json:"status"            orm:"status"            description:""`
	TargetType       string      `json:"target_type"       orm:"target_type"       description:"接收范围(all全部 users指定用户)"`
	TargetIds        *gjson.Json `json:"target_ids"        orm:"target_ids"        description:"指定接收用户ID数组"`
	PublishedAt      *gtime.Time `json:"published_at"      orm:"published_at"      description:""`
	Sort             int         `json:"sort"              orm:"sort"              description:""`
	Remark           string      `json:"remark"            orm:"remark"            description:""`
	CreatedBy        int64       `json:"created_by"        orm:"created_by"        description:""`
	UpdatedBy        int64       `json:"updated_by"        orm:"updated_by"        description:""`
	DeletedBy        int64       `json:"deleted_by"        orm:"deleted_by"        description:""`
	CreatedAt        *gtime.Time `json:"created_at"        orm:"created_at"        description:""`
	UpdatedAt        *gtime.Time `json:"updated_at"        orm:"updated_at"        description:""`
	DeletedAt        *gtime.Time `json:"deleted_at"        orm:"deleted_at"        description:""`
	DeleteBatchId    int64       `json:"delete_batch_id"   orm:"delete_batch_id"   description:"所属主记录删除批次；独立删除为空"`
}
