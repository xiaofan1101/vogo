// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// AdminNotice is the golang structure of table admin_notice for DAO operations like Where/Data.
type AdminNotice struct {
	g.Meta           `orm:"table:admin_notice, do:true"`
	SourceKind       any         // 通知来源分类：公告、系统提醒或任务告警
	SourceKey        any         // 系统事件幂等标识，弱引用；允许源事件清理后失联
	DeliverySettings *gjson.Json // 首次发布的渠道与短信模板变量配置；发布后修改不重复投递，补发时按它投递
	Id               any         //
	TenantId         any         //
	Title            any         //
	Content          any         //
	TextParams       *gjson.Json // 系统站内信（source_kind 为 system、task）标题和正文共用的参数：这两类的 title、content 存翻译编码，读出时按查看人的语言渲染；公告是用户填写的内容，不用这一列
	Type             any         // 类型(1通知 2公告)
	Status           any         //
	TargetType       any         // 接收范围(all全部 users指定用户 depts指定部门含下级 roles指定角色)
	TargetIds        *gjson.Json // 指定的接收用户、部门或角色ID数组，弱引用；发布时展开成账号，已停用或删除的不产生接收人
	PublishedAt      *gtime.Time //
	Remark           any         //
	CreatedBy        any         //
	UpdatedBy        any         //
	DeletedBy        any         //
	CreatedAt        *gtime.Time //
	UpdatedAt        *gtime.Time //
	DeletedAt        *gtime.Time //
	DeleteBatchId    any         // 所属主记录删除批次；独立删除为空
}
