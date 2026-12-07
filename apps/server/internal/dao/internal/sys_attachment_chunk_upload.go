// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// SysAttachmentChunkUploadDao is the data access object for the table sys_attachment_chunk_upload.
type SysAttachmentChunkUploadDao struct {
	table    string                          // table is the underlying table name of the DAO.
	group    string                          // group is the database configuration group name of the current DAO.
	columns  SysAttachmentChunkUploadColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler              // handlers for customized model modification.
}

// SysAttachmentChunkUploadColumns defines and stores column names for the table sys_attachment_chunk_upload.
type SysAttachmentChunkUploadColumns struct {
	Id              string //
	TenantId        string //
	CreatedBy       string // 开始上传的后台用户；只有本人能继续、合并或取消（弱关系，用户删除后记录照常过期清理）
	FileName        string //
	FileSize        string //
	LastModified    string // 浏览器报告的文件修改时间（毫秒），与文件名、大小、第 0 片哈希一起判断重新选中的是不是同一个文件
	HeadSha256      string // 第 0 片的 SHA-256（十六进制）；收到第 0 片时核对
	ChunkSize       string //
	ChunkCount      string //
	MimeType        string //
	StorageConfigId string // 分片和合并后文件所在的平台存储配置 sys_storage_config.id；开始上传时标为已使用，不能删除或改位置
	AttachmentId    string // 合并成功后登记的附件 ID，开始上传时预先生成并用于对象路径；合并完成前附件不存在（弱关系）
	Locator         string // 合并后文件的对象定位（与附件删除队列相同的格式）
	RemoteUploadId  string // S3、MinIO、OSS 分片上传的 UploadId；本地存储为空，收到第 0 片时创建
	QueueId         string // 合并时登记的附件上传补偿记录 sys_attachment_delete_queue.id，0 表示还没开始合并（弱关系）
	Status          string // uploading 上传中，merging 合并中，done 已登记为附件，failed 合并失败
	Error           string //
	TextParams      string // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	ActiveAt        string // 最后一次开始上传或收到分片的时间；超过 24 小时未更新的记录由清理任务删除
	HeartbeatAt     string // 合并中的心跳；超过 2 分钟未更新视为合并中断，下次查询状态时重新合并
	MergeToken      string // 负责本次合并的服务器领到的编号；心跳、登记附件和记录失败都以它为条件，合并被接手后原来的合并不能再改记录
	OperLogId       string // 开始上传那次请求的操作日志 sys_log.id：一次上传只记这一条，分片、合并、查询进度不另记；上传完成、合并失败、取消或过期时写入结果（弱关系）
	CreatedAt       string //
	UpdatedAt       string //
}

// sysAttachmentChunkUploadColumns holds the columns for the table sys_attachment_chunk_upload.
var sysAttachmentChunkUploadColumns = SysAttachmentChunkUploadColumns{
	Id:              "id",
	TenantId:        "tenant_id",
	CreatedBy:       "created_by",
	FileName:        "file_name",
	FileSize:        "file_size",
	LastModified:    "last_modified",
	HeadSha256:      "head_sha256",
	ChunkSize:       "chunk_size",
	ChunkCount:      "chunk_count",
	MimeType:        "mime_type",
	StorageConfigId: "storage_config_id",
	AttachmentId:    "attachment_id",
	Locator:         "locator",
	RemoteUploadId:  "remote_upload_id",
	QueueId:         "queue_id",
	Status:          "status",
	Error:           "error",
	TextParams:      "text_params",
	ActiveAt:        "active_at",
	HeartbeatAt:     "heartbeat_at",
	MergeToken:      "merge_token",
	OperLogId:       "oper_log_id",
	CreatedAt:       "created_at",
	UpdatedAt:       "updated_at",
}

// NewSysAttachmentChunkUploadDao creates and returns a new DAO object for table data access.
func NewSysAttachmentChunkUploadDao(handlers ...gdb.ModelHandler) *SysAttachmentChunkUploadDao {
	return &SysAttachmentChunkUploadDao{
		group:    "default",
		table:    "sys_attachment_chunk_upload",
		columns:  sysAttachmentChunkUploadColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *SysAttachmentChunkUploadDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *SysAttachmentChunkUploadDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *SysAttachmentChunkUploadDao) Columns() SysAttachmentChunkUploadColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *SysAttachmentChunkUploadDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *SysAttachmentChunkUploadDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *SysAttachmentChunkUploadDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
