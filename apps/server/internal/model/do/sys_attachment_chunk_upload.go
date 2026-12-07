// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// SysAttachmentChunkUpload is the golang structure of table sys_attachment_chunk_upload for DAO operations like Where/Data.
type SysAttachmentChunkUpload struct {
	g.Meta          `orm:"table:sys_attachment_chunk_upload, do:true"`
	Id              any         //
	TenantId        any         //
	CreatedBy       any         // 开始上传的后台用户；只有本人能继续、合并或取消（弱关系，用户删除后记录照常过期清理）
	FileName        any         //
	FileSize        any         //
	LastModified    any         // 浏览器报告的文件修改时间（毫秒），与文件名、大小、第 0 片哈希一起判断重新选中的是不是同一个文件
	HeadSha256      any         // 第 0 片的 SHA-256（十六进制）；收到第 0 片时核对
	ChunkSize       any         //
	ChunkCount      any         //
	MimeType        any         //
	StorageConfigId any         // 分片和合并后文件所在的平台存储配置 sys_storage_config.id；开始上传时标为已使用，不能删除或改位置
	AttachmentId    any         // 合并成功后登记的附件 ID，开始上传时预先生成并用于对象路径；合并完成前附件不存在（弱关系）
	Locator         any         // 合并后文件的对象定位（与附件删除队列相同的格式）
	RemoteUploadId  any         // S3、MinIO、OSS 分片上传的 UploadId；本地存储为空，收到第 0 片时创建
	QueueId         any         // 合并时登记的附件上传补偿记录 sys_attachment_delete_queue.id，0 表示还没开始合并（弱关系）
	Status          any         // uploading 上传中，merging 合并中，done 已登记为附件，failed 合并失败
	Error           any         //
	TextParams      *gjson.Json // error 的参数：失败原因存翻译编码，读出时按查看人的语言渲染
	ActiveAt        *gtime.Time // 最后一次开始上传或收到分片的时间；超过 24 小时未更新的记录由清理任务删除
	HeartbeatAt     *gtime.Time // 合并中的心跳；超过 2 分钟未更新视为合并中断，下次查询状态时重新合并
	MergeToken      any         // 负责本次合并的服务器领到的编号；心跳、登记附件和记录失败都以它为条件，合并被接手后原来的合并不能再改记录
	OperLogId       any         // 开始上传那次请求的操作日志 sys_log.id：一次上传只记这一条，分片、合并、查询进度不另记；上传完成、合并失败、取消或过期时写入结果（弱关系）
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
}
