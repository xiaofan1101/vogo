// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiAppDao is the data access object for the table open_api_app.
type OpenApiAppDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  OpenApiAppColumns  // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// OpenApiAppColumns defines and stores column names for the table open_api_app.
type OpenApiAppColumns struct {
	Id                  string //
	TenantId            string //
	Name                string //
	Description         string //
	OwnerType           string // 应用类型：tenant 自有应用，developer 开发者应用
	DeveloperId         string // 所属开发者，同租户强引用；自有应用为 0
	Status              string // pending 待审批、active 已启用、disabled 已停用、rejected 已驳回
	ApiCodes            string // 授权的接口代码数组
	ConfigAppId         string // 同租户配置应用权限引用；0 表示未配置，失效或失联拒绝访问
	ConfigEnvironmentId string // 同租户配置环境权限引用，必须属于配置应用；失效或失联拒绝访问
	NamespaceScopes     string // 配置命名空间访问策略白名单
	JobId               string // 同租户任务权限引用；0 表示未配置，失效或失联拒绝执行
	IpAllowlist         string // 来源 IP 白名单（地址或 CIDR），为空不限，最多 50 条
	IpAllowlistRequired string // 管理员要求必须设 IP 白名单
	RateLimitPerMinute  string // 每分钟调用额度，1–6000
	DailyQuota          string // 每个 UTC 自然日的调用配额，0 不限
	PendingApiCodes     string // 待审批的申请接口；非空表示有待审批的应用申请或授权申请
	PendingReason       string // 申请理由
	PendingAt           string //
	ReviewRemark        string // 最近一次审批意见；驳回时必填
	ReviewedBy          string // 最近一次审批人弱引用
	ReviewedAt          string //
	ContactEmail        string // 自有应用的负责人邮箱，接收 Token 到期提醒
	LastUsedAt          string //
	Remark              string //
	CreatedBy           string // 操作人弱引用；开发者创建时为 0
	UpdatedBy           string // 最后操作的管理员弱引用；开发者修改时为 0
	CreatedAt           string //
	UpdatedAt           string //
}

// openApiAppColumns holds the columns for the table open_api_app.
var openApiAppColumns = OpenApiAppColumns{
	Id:                  "id",
	TenantId:            "tenant_id",
	Name:                "name",
	Description:         "description",
	OwnerType:           "owner_type",
	DeveloperId:         "developer_id",
	Status:              "status",
	ApiCodes:            "api_codes",
	ConfigAppId:         "config_app_id",
	ConfigEnvironmentId: "config_environment_id",
	NamespaceScopes:     "namespace_scopes",
	JobId:               "job_id",
	IpAllowlist:         "ip_allowlist",
	IpAllowlistRequired: "ip_allowlist_required",
	RateLimitPerMinute:  "rate_limit_per_minute",
	DailyQuota:          "daily_quota",
	PendingApiCodes:     "pending_api_codes",
	PendingReason:       "pending_reason",
	PendingAt:           "pending_at",
	ReviewRemark:        "review_remark",
	ReviewedBy:          "reviewed_by",
	ReviewedAt:          "reviewed_at",
	ContactEmail:        "contact_email",
	LastUsedAt:          "last_used_at",
	Remark:              "remark",
	CreatedBy:           "created_by",
	UpdatedBy:           "updated_by",
	CreatedAt:           "created_at",
	UpdatedAt:           "updated_at",
}

// NewOpenApiAppDao creates and returns a new DAO object for table data access.
func NewOpenApiAppDao(handlers ...gdb.ModelHandler) *OpenApiAppDao {
	return &OpenApiAppDao{
		group:    "default",
		table:    "open_api_app",
		columns:  openApiAppColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiAppDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiAppDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiAppDao) Columns() OpenApiAppColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiAppDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiAppDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiAppDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
