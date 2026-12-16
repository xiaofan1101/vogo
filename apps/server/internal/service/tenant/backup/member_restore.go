package backup

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/tenancy"
	systemconfig "vogo/internal/service/system/config"
)

// restoreKeptRows 是一张回滚的表里属于会员、恢复回原租户时保持现状的行：现有的这些行不删，备份里的这些行不写。
// condition 是这些行的条件（列名不带表名），$1 是租户号，args 依次是 $2、$3……
type restoreKeptRows struct {
	condition string
	args      []any
}

// memberAvatarKeptCondition 是会员头像附件的条件：恢复前会员引用的（会员不回滚，头像要还在），和备份里会员引用的
// （注销后清理掉的头像不能随附件表回来，见 loadBackupMemberAvatarsTx）。%[1]s 是附件编号所在的列，%[2]s 是会员表。
const memberAvatarKeptCondition = `%[1]s IN (SELECT avatar_attachment_id FROM %[2]s WHERE tenant_id = $1 AND avatar_attachment_id IS NOT NULL)
	OR %[1]s IN (SELECT id FROM pg_temp.` + backupMemberAvatarTable + `)`

// memberKeptRows 返回 table 里恢复回原租户时保持现状的会员行，没有时 ok 为 false。
func memberKeptRows(table string) (restoreKeptRows, bool, error) {
	switch table {
	case "sys_config":
		// 会员短信登录配置。
		return restoreKeptRows{condition: "key = $2", args: []any{systemconfig.MemberSMSLoginKey}}, true, nil
	case "sys_attachment", "sys_attachment_delete_queue":
		// 会员头像附件和它的删除队列。
		memberTable, err := tenancy.TenantQualifiedTable("tenant_member")
		if err != nil {
			return restoreKeptRows{}, false, err
		}
		column := map[string]string{"sys_attachment": "id", "sys_attachment_delete_queue": "attachment_id"}[table]
		return restoreKeptRows{condition: fmt.Sprintf(memberAvatarKeptCondition, column, memberTable)}, true, nil
	}
	return restoreKeptRows{}, false, nil
}

// postgresBigintArray 把编号写成 PostgreSQL 数组字面量（如 {1,2}），传给 $n::bigint[]。
func postgresBigintArray(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// backupMemberAvatarTable 是写回事务里的临时表，放备份里会员引用的头像附件编号。会员可能有几百万个，编号放进数据库，不放内存。
const backupMemberAvatarTable = "restore_backup_member_avatar"

// loadBackupMemberAvatarsTx 在写回事务里建临时表（提交或回滚时自动删除），按批读备份里的会员表，写进会员引用的头像附件编号。
// 会员表本身不写回（restoreKeptTable）。
func loadBackupMemberAvatarsTx(ctx context.Context, tx gdb.TX, archive *backupArchiveReader) error {
	if _, err := tx.ExecContext(ctx, "CREATE TEMP TABLE "+backupMemberAvatarTable+" (id bigint PRIMARY KEY) ON COMMIT DROP"); err != nil {
		return err
	}
	qualified, err := tenancy.TenantQualifiedTable("tenant_member")
	if err != nil {
		return err
	}
	table, ok := archive.table(qualified)
	if !ok {
		return nil
	}
	return archive.readTable(table, func(batch backupRowBatch) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO pg_temp.`+backupMemberAvatarTable+` (id)
			SELECT DISTINCT (m->>'avatar_attachment_id')::bigint FROM jsonb_array_elements($1::jsonb) m
			 WHERE COALESCE((m->>'avatar_attachment_id')::bigint, 0) > 0
			ON CONFLICT DO NOTHING`, batch.jsonArray())
		return err
	})
}
