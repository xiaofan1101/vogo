// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ConfigNamespace is the golang structure of table config_namespace for DAO operations like Where/Data.
type ConfigNamespace struct {
	g.Meta               `orm:"table:config_namespace, do:true"`
	Id                   any         //
	TenantId             any         //
	AppId                any         //
	ClusterId            any         //
	Name                 any         //
	Format               any         //
	IsPublic             any         // 是否允许同租户其他应用关联
	CurrentReleaseId     any         //
	CurrentGrayReleaseId any         //
	DraftVersion         any         //
	NotificationId       any         // 发布通知 ID：发布、回滚、审批通过、停止灰度时换新值，长轮询客户端看到变化就重新拉取配置；0 表示还没有发布
	Status               any         //
	Remark               any         //
	CreatedBy            any         //
	UpdatedBy            any         //
	DeletedBy            any         //
	CreatedAt            *gtime.Time //
	UpdatedAt            *gtime.Time //
	DeletedAt            *gtime.Time //
}
