package backup

import (
	"slices"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
)

// 恢复回原租户怎么读备份：先在事务外打开备份文件、核对 manifest（格式和版本、是这个租户的备份、列出的文件都在、有租户行）；
// 写回事务里要跨行、跨表处理的表先按批写进暂存表（restore_stage.go），其余的按 manifest 的顺序一批批读、一批批写回
// （restoreTenantTablesTx）。每张表读完核对行数和校验值，对不上整次恢复回滚并报出是哪张表。内存里最多一批。

// restoreKeptTable 判断一张租户表恢复时是不是整表保持现状（不删现有的行，备份里的不写）：
//   - 会员数据（consts.MemberTables）：会员不回滚，2026-12-15 维护人定；
//   - 日志和按日志对待的记录、流水（consts.LogTables）：日志谁都删不掉，恢复保留租户现有的，备份里的不再写一遍，可随备份查阅。
//     恢复时系统新写的记录（取消流程的事件）由 restoreFlowRewrite 追加；
//   - 进行中的大文件分片上传（attachmentChunkUploadTables）：指向存储里还没合并的分片；
//   - 管理员登录安全表（adminSecurityRestoreTables）：会话版本、一次性的登录票据；
//   - 从日志算出来的按天计数（logDerivedRestoreTables）：日志不回滚，计数跟着保持现状才对得上。
func restoreKeptTable(table string) bool {
	return slices.Contains(consts.MemberTables, table) || slices.Contains(consts.LogTables, table) ||
		slices.Contains(attachmentChunkUploadTables, table) || slices.Contains(adminSecurityRestoreTables, table) ||
		slices.Contains(logDerivedRestoreTables, table)
}

// logDerivedRestoreTables 是从日志表算出来的汇总：后台登录日志按天计数（工作台的活跃趋势）。
var logDerivedRestoreTables = []string{"sys_login_daily"}

// attachmentChunkUploadTables 是进行中的大文件分片上传（续传记录和已收到的分片），恢复时保留租户当前的记录。
var attachmentChunkUploadTables = []string{"sys_attachment_chunk_upload", "sys_attachment_chunk_part"}

// adminSecurityRestoreTables 是恢复时整表保持现状的管理员登录相关表：会话版本（含会员的行，恢复后管理员的再统一换新）
// 和企业身份源一次性的登录票据。
var adminSecurityRestoreTables = []string{"auth_session_version", "admin_identity_ticket"}

// tenantRestoreSource 是写回事务之前打开并核对过的备份文件。
type tenantRestoreSource struct {
	archive *backupArchiveReader
}

// prepareTenantRestore 核对备份里有租户行；其余核对在写回事务里做（暂存表上），不通过时整次回滚。
func prepareTenantRestore(archive *backupArchiveReader) (tenantRestoreSource, error) {
	if table, ok := archive.table("public.tenant"); !ok || table.Rows != 1 {
		return tenantRestoreSource{}, inputerror.New(consts.CodeParamInvalid, "backup.tenant_metadata_missing")
	}
	return tenantRestoreSource{archive: archive}, nil
}
