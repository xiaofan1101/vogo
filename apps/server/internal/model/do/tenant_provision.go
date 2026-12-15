// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantProvision is the golang structure of table tenant_provision for DAO operations like Where/Data.
type TenantProvision struct {
	g.Meta                  `orm:"table:tenant_provision, do:true"`
	TenantId                any         // 要建的租户号；创建中的先占住，新增租户时不能再用
	Name                    any         //
	PackageId               any         //
	ContactName             any         //
	ContactPhone            any         //
	ContactEmail            any         //
	Domain                  any         // 独立域名，空表示不绑定；创建中的先占住（不区分大小写）
	ExpireAt                *gtime.Time //
	GraceDays               any         //
	Status                  any         // 建好后的租户状态: 1启用 2停用 3已过期 4宽限期
	Sort                    any         //
	Remark                  any         //
	QuotaOverrides          *gjson.Json // 新增时填的配额覆盖值：{"max_users": 50, "max_storage": 1024, "rate_limit_scale": 20}，只有填了的项；建好后写进 tenant 的 quota_* 列
	Reprovision             any         // 用数据已清除的租户的原租户号重新开通：建之前核对旧租户行是已清除的并删掉它，其余和新增一样从零建，不带旧数据
	AdminUserId             any         // 要建的租户管理员的用户编号，新增时生成，重试也用它
	AdminPasswordHash       any         // 管理员初始密码的 bcrypt 哈希；明文只在新增租户的响应里出现一次
	AdminMustChangePassword any         // 管理员首次登录是否必须改密码，按新增时的安全配置记下
	CreatedBy               any         // 新增租户的平台用户，建好后记为租户和内置数据的创建人
	State                   any         // 处理状态: pending 排队/等待重试，running 创建中，failed 创建失败（重试或取消）
	Attempts                any         // 已领取处理的次数；失败后重试清零
	Error                   any         // 最近一次失败的原因编码，按查看人的语言显示；参数在 text_params
	TextParams              *gjson.Json // error 的参数
	LeaseUntil              *gtime.Time // 创建中的租约到期时间；处理的 Server 退出后，过期的行由别的 Server 重新领取
	NextAttemptAt           *gtime.Time // 最早可以领取的时间；临时失败后按退避推后
	CreatedAt               *gtime.Time //
	UpdatedAt               *gtime.Time //
}
