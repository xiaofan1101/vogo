// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantProvision is the golang structure for table tenant_provision.
type TenantProvision struct {
	TenantId                string      `json:"tenant_id"                  orm:"tenant_id"                  description:"要建的租户号；创建中的先占住，新增租户时不能再用"`
	Name                    string      `json:"name"                       orm:"name"                       description:""`
	PackageId               string      `json:"package_id"                 orm:"package_id"                 description:""`
	ContactName             string      `json:"contact_name"               orm:"contact_name"               description:""`
	ContactPhone            string      `json:"contact_phone"              orm:"contact_phone"              description:""`
	ContactEmail            string      `json:"contact_email"              orm:"contact_email"              description:""`
	Domain                  string      `json:"domain"                     orm:"domain"                     description:"独立域名，空表示不绑定；创建中的先占住（不区分大小写）"`
	ExpireAt                *gtime.Time `json:"expire_at"                  orm:"expire_at"                  description:""`
	GraceDays               int         `json:"grace_days"                 orm:"grace_days"                 description:""`
	Status                  int         `json:"status"                     orm:"status"                     description:"建好后的租户状态: 1启用 2停用 3已过期 4宽限期"`
	Sort                    int         `json:"sort"                       orm:"sort"                       description:""`
	Remark                  string      `json:"remark"                     orm:"remark"                     description:""`
	QuotaOverrides          *gjson.Json `json:"quota_overrides"            orm:"quota_overrides"            description:"新增时填的配额覆盖值：{\"max_users\": 50, \"max_storage\": 1024, \"rate_limit_scale\": 20}，只有填了的项；建好后写进 tenant 的 quota_* 列"`
	Reprovision             bool        `json:"reprovision"                orm:"reprovision"                description:"用数据已清除的租户的原租户号重新开通：建之前核对旧租户行是已清除的并删掉它，其余和新增一样从零建，不带旧数据"`
	AdminUserId             int64       `json:"admin_user_id"              orm:"admin_user_id"              description:"要建的租户管理员的用户编号，新增时生成，重试也用它"`
	AdminPasswordHash       string      `json:"admin_password_hash"        orm:"admin_password_hash"        description:"管理员初始密码的 bcrypt 哈希；明文只在新增租户的响应里出现一次"`
	AdminMustChangePassword bool        `json:"admin_must_change_password" orm:"admin_must_change_password" description:"管理员首次登录是否必须改密码，按新增时的安全配置记下"`
	CreatedBy               int64       `json:"created_by"                 orm:"created_by"                 description:"新增租户的平台用户，建好后记为租户和内置数据的创建人"`
	State                   string      `json:"state"                      orm:"state"                      description:"处理状态: pending 排队/等待重试，running 创建中，failed 创建失败（重试或取消）"`
	Attempts                int         `json:"attempts"                   orm:"attempts"                   description:"已领取处理的次数；失败后重试清零"`
	Error                   string      `json:"error"                      orm:"error"                      description:"最近一次失败的原因编码，按查看人的语言显示；参数在 text_params"`
	TextParams              *gjson.Json `json:"text_params"                orm:"text_params"                description:"error 的参数"`
	LeaseUntil              *gtime.Time `json:"lease_until"                orm:"lease_until"                description:"创建中的租约到期时间；处理的 Server 退出后，过期的行由别的 Server 重新领取"`
	NextAttemptAt           *gtime.Time `json:"next_attempt_at"            orm:"next_attempt_at"            description:"最早可以领取的时间；临时失败后按退避推后"`
	CreatedAt               *gtime.Time `json:"created_at"                 orm:"created_at"                 description:""`
	UpdatedAt               *gtime.Time `json:"updated_at"                 orm:"updated_at"                 description:""`
}
