// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// DiagnosticCaptureChunkDao is the data access object for the table diagnostic_capture_chunk.
type DiagnosticCaptureChunkDao struct {
	table    string                        // table is the underlying table name of the DAO.
	group    string                        // group is the database configuration group name of the current DAO.
	columns  DiagnosticCaptureChunkColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler            // handlers for customized model modification.
}

// DiagnosticCaptureChunkColumns defines and stores column names for the table diagnostic_capture_chunk.
type DiagnosticCaptureChunkColumns struct {
	TenantId  string // 所属租户，与采集记录一致
	CaptureId string // 所属采集记录编号
	Seq       string // 分片序号，从 0 开始连续
	Data      string // 分片内容，每片最大 256 KiB
	CreatedAt string //
}

// diagnosticCaptureChunkColumns holds the columns for the table diagnostic_capture_chunk.
var diagnosticCaptureChunkColumns = DiagnosticCaptureChunkColumns{
	TenantId:  "tenant_id",
	CaptureId: "capture_id",
	Seq:       "seq",
	Data:      "data",
	CreatedAt: "created_at",
}

// NewDiagnosticCaptureChunkDao creates and returns a new DAO object for table data access.
func NewDiagnosticCaptureChunkDao(handlers ...gdb.ModelHandler) *DiagnosticCaptureChunkDao {
	return &DiagnosticCaptureChunkDao{
		group:    "default",
		table:    "diagnostic_capture_chunk",
		columns:  diagnosticCaptureChunkColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *DiagnosticCaptureChunkDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *DiagnosticCaptureChunkDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *DiagnosticCaptureChunkDao) Columns() DiagnosticCaptureChunkColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *DiagnosticCaptureChunkDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *DiagnosticCaptureChunkDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *DiagnosticCaptureChunkDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
