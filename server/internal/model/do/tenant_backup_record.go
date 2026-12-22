// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantBackupRecord is the golang structure of table tenant_backup_record for DAO operations like Where/Data.
type TenantBackupRecord struct {
	g.Meta          `orm:"table:tenant_backup_record, do:true"`
	Id              any         //
	TenantId        any         //
	Type            any         // 类型: manual 平台人工备份/archive 删除前归档/data_export 租户自助数据导出
	Status          any         // 状态: queued/running/success/failed/expired（expired 仅数据导出，文件已按保留期清理）
	Path            any         //
	Size            any         //
	Error           any         //
	Remark          any         //
	Language        any         // 发起数据导出的人的界面语言（zh-CN、en-US、zh-TW 等，见 i18n.Languages），导出包里的说明文件按这个语言生成；备份和归档用默认语言
	CreatedBy       any         //
	UpdatedBy       any         //
	CreatedAt       *gtime.Time //
	UpdatedAt       *gtime.Time //
	Driver          any         // 备份文件存储驱动: local/s3/minio/oss/cos/us3，非 local 时与 storage_config_id 对应的存储配置一致
	ObjectKey       any         // 对象存储 Key，本地存储时为本地路径
	Attempts        any         // 已领取执行次数，恢复重试也计入
	LeaseToken      any         // 当前执行租约标识，防止过期执行者覆盖结果
	LeaseUntil      *gtime.Time // 当前执行租约到期时间
	NextAttemptAt   *gtime.Time // 下一次可领取时间
	StartedAt       *gtime.Time // 最近一次执行开始时间
	FinishedAt      *gtime.Time // 最终完成时间
	ExpiresAt       *gtime.Time // 数据导出文件和下载资格的到期时间；仅 data_export 有值
	Progress        *gjson.Json // 人工备份、删除前归档的断点：做完的表和进行中的表写到哪一批（主键、行数、压缩片段的长度和校验状态），中断后接着做
	StorageConfigId any         // 文件同步到的平台存储配置（sys_storage_config.id）；NULL 表示只存本地备份目录。创建时按系统配置的备份存放位置记下，之后的上传、下载和清理都用这一套
}
