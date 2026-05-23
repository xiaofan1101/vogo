// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// TenantBackupRecord is the golang structure of table tenant_backup_record for DAO operations like Where/Data.
type TenantBackupRecord struct {
	g.Meta    `orm:"table:tenant_backup_record, do:true"`
	Id        any         //
	TenantId  any         //
	Type      any         //
	Status    any         // 状态: queued/running/success/failed/restored
	Path      any         //
	Size      any         //
	Error     any         //
	Remark    any         //
	CreatedBy any         //
	UpdatedBy any         //
	CreatedAt *gtime.Time //
	UpdatedAt *gtime.Time //
	Driver    any         // 备份文件存储驱动: local/s3/minio/oss
	ObjectKey any         // 对象存储 Key，本地存储时为本地路径
	Url       any         // 对象存储公开访问地址，可为空
}
