// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// OpenApiCallLogDao is the data access object for the table open_api_call_log.
type OpenApiCallLogDao struct {
	table    string                // table is the underlying table name of the DAO.
	group    string                // group is the database configuration group name of the current DAO.
	columns  OpenApiCallLogColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler    // handlers for customized model modification.
}

// OpenApiCallLogColumns defines and stores column names for the table open_api_call_log.
type OpenApiCallLogColumns struct {
	Id             string //
	TenantId       string //
	AppId          string // 调用方应用，允许失联的弱引用；公开接口为 0
	TokenKey       string // Token 的 Key ID，不含密钥
	RegistrationId string // 接口注册记录，允许失联的弱引用
	ApiCode        string //
	Method         string //
	Path           string // 实际请求路径，不含查询串
	ClientIp       string //
	UserAgent      string //
	HttpStatus     string //
	Result         string // ok 通过、denied 被拒、limited 限流或配额、error 业务出错
	Reason         string // 被拒原因编码，通过时为空
	DurationMs     string //
	TraceId        string //
	CreatedAt      string //
}

// openApiCallLogColumns holds the columns for the table open_api_call_log.
var openApiCallLogColumns = OpenApiCallLogColumns{
	Id:             "id",
	TenantId:       "tenant_id",
	AppId:          "app_id",
	TokenKey:       "token_key",
	RegistrationId: "registration_id",
	ApiCode:        "api_code",
	Method:         "method",
	Path:           "path",
	ClientIp:       "client_ip",
	UserAgent:      "user_agent",
	HttpStatus:     "http_status",
	Result:         "result",
	Reason:         "reason",
	DurationMs:     "duration_ms",
	TraceId:        "trace_id",
	CreatedAt:      "created_at",
}

// NewOpenApiCallLogDao creates and returns a new DAO object for table data access.
func NewOpenApiCallLogDao(handlers ...gdb.ModelHandler) *OpenApiCallLogDao {
	return &OpenApiCallLogDao{
		group:    "default",
		table:    "open_api_call_log",
		columns:  openApiCallLogColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *OpenApiCallLogDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *OpenApiCallLogDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *OpenApiCallLogDao) Columns() OpenApiCallLogColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *OpenApiCallLogDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *OpenApiCallLogDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *OpenApiCallLogDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
