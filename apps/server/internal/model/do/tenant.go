// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// Tenant is the golang structure of table tenant for DAO operations like Where/Data.
type Tenant struct {
	g.Meta              `orm:"table:tenant, do:true"`
	Id                  any         //
	Name                any         //
	Status              any         // 状态: 1启用 2停用 3已过期 4宽限期
	Remark              any         //
	CreatedAt           *gtime.Time //
	UpdatedAt           *gtime.Time //
	PackageId           any         // 关联套餐ID
	ContactName         any         // 联系人姓名
	ContactPhone        any         // 联系人电话
	ContactEmail        any         // 联系人邮箱
	Domain              any         // 独立域名
	ExpireAt            *gtime.Time // 到期时间
	GraceDays           any         // 宽限天数
	Sort                any         // 排序
	CreatedBy           any         //
	UpdatedBy           any         //
	DeletedBy           any         //
	DeletedAt           *gtime.Time //
	ArchiveStatus       any         // 归档状态: active/archived/purging/purged
	ArchivedAt          *gtime.Time // 归档完成时间
	PurgeAfter          *gtime.Time // 允许清理租户数据的最早时间
	QuotaMaxUsers       any         // 用户数配额覆盖值；为空时用套餐的值，0 表示不限
	QuotaMaxStorage     any         // 存储配额覆盖值；为空时用套餐的值，0 表示不限
	QuotaRateLimitScale any         // 后台限流倍率（1-1000，租户额度=每账号额度×倍率）；为空时用默认倍率 10
}
