// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantProvisionDao is the data access object for the table tenant_provision.
type TenantProvisionDao struct {
	table    string                 // table is the underlying table name of the DAO.
	group    string                 // group is the database configuration group name of the current DAO.
	columns  TenantProvisionColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler     // handlers for customized model modification.
}

// TenantProvisionColumns defines and stores column names for the table tenant_provision.
type TenantProvisionColumns struct {
	TenantId                string // 要建的租户号；创建中的先占住，新增租户时不能再用
	Name                    string //
	PackageId               string //
	ContactName             string //
	ContactPhone            string //
	ContactEmail            string //
	Domain                  string // 独立域名，空表示不绑定；创建中的先占住（不区分大小写）
	ExpireAt                string //
	GraceDays               string //
	Status                  string // 建好后的租户状态: 1启用 2停用 3已过期 4宽限期
	Sort                    string //
	Remark                  string //
	QuotaOverrides          string // 新增时填的配额覆盖值：{"max_users": 50, "max_storage": 1024, "rate_limit_scale": 20}，只有填了的项；建好后写进 tenant 的 quota_* 列
	Reprovision             string // 用数据已清除的租户的原租户号重新开通：建之前核对旧租户行是已清除的并删掉它，其余和新增一样从零建，不带旧数据
	AdminUserId             string // 要建的租户管理员的用户编号，新增时生成，重试也用它
	AdminPasswordHash       string // 管理员初始密码的 bcrypt 哈希；明文只在新增租户的响应里出现一次
	AdminMustChangePassword string // 管理员首次登录是否必须改密码，按新增时的安全配置记下
	CreatedBy               string // 新增租户的平台用户，建好后记为租户和内置数据的创建人
	State                   string // 处理状态: pending 排队/等待重试，running 创建中，failed 创建失败（重试或取消）
	Attempts                string // 已领取处理的次数；失败后重试清零
	Error                   string // 最近一次失败的原因编码，按查看人的语言显示；参数在 text_params
	TextParams              string // error 的参数
	LeaseUntil              string // 创建中的租约到期时间；处理的 Server 退出后，过期的行由别的 Server 重新领取
	NextAttemptAt           string // 最早可以领取的时间；临时失败后按退避推后
	CreatedAt               string //
	UpdatedAt               string //
}

// tenantProvisionColumns holds the columns for the table tenant_provision.
var tenantProvisionColumns = TenantProvisionColumns{
	TenantId:                "tenant_id",
	Name:                    "name",
	PackageId:               "package_id",
	ContactName:             "contact_name",
	ContactPhone:            "contact_phone",
	ContactEmail:            "contact_email",
	Domain:                  "domain",
	ExpireAt:                "expire_at",
	GraceDays:               "grace_days",
	Status:                  "status",
	Sort:                    "sort",
	Remark:                  "remark",
	QuotaOverrides:          "quota_overrides",
	Reprovision:             "reprovision",
	AdminUserId:             "admin_user_id",
	AdminPasswordHash:       "admin_password_hash",
	AdminMustChangePassword: "admin_must_change_password",
	CreatedBy:               "created_by",
	State:                   "state",
	Attempts:                "attempts",
	Error:                   "error",
	TextParams:              "text_params",
	LeaseUntil:              "lease_until",
	NextAttemptAt:           "next_attempt_at",
	CreatedAt:               "created_at",
	UpdatedAt:               "updated_at",
}

// NewTenantProvisionDao creates and returns a new DAO object for table data access.
func NewTenantProvisionDao(handlers ...gdb.ModelHandler) *TenantProvisionDao {
	return &TenantProvisionDao{
		group:    "default",
		table:    "tenant_provision",
		columns:  tenantProvisionColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantProvisionDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantProvisionDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantProvisionDao) Columns() TenantProvisionColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantProvisionDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantProvisionDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *TenantProvisionDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
