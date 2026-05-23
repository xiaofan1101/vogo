// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Tenant is the golang structure of table tenant for DAO operations like Where/Data.
type Tenant struct {
	g.Meta        `orm:"table:tenant, do:true"`
	Id            any         //
	Name          any         //
	SchemaMode    any         //
	SchemaName    any         //
	DbHost        any         //
	Status        any         // 状态: 1启用 2停用 3已过期 4宽限期
	Remark        any         //
	CreatedAt     *gtime.Time //
	UpdatedAt     *gtime.Time //
	PackageId     any         // 关联套餐ID
	ContactName   any         // 联系人姓名
	ContactPhone  any         // 联系人电话
	ContactEmail  any         // 联系人邮箱
	Domain        any         // 独立域名
	Logo          any         // 租户Logo URL
	Theme         *gjson.Json // 主题定制JSON
	ExpireAt      *gtime.Time // 到期时间
	GraceDays     any         // 宽限天数
	Sort          any         // 排序
	CreatedBy     any         //
	UpdatedBy     any         //
	DeletedBy     any         //
	DeletedAt     *gtime.Time //
	ArchiveStatus any         // 归档状态: active/pending/archived/purged
	ArchivedAt    *gtime.Time // 归档完成时间
	PurgeAfter    *gtime.Time // 允许清理租户 schema 的最早时间
	SystemName    any         // 租户前台显示系统名称
}
