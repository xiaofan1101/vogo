package backup

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"vogo/internal/consts"
	"vogo/internal/library/tenancy"
	systemconfig "vogo/internal/service/system/config"
)

// dropMemberRestore 让恢复回原租户不动会员数据（consts.MemberTables）：备份里的会员表不写回，写回时也不删租户现有的会员表行
// （不在写回的表里）。返回备份里会员引用的头像附件，写回附件表时和恢复前会员引用的头像一起保持现状（见 memberKeptRows）。
func dropMemberRestore(tables map[string]json.RawMessage) ([]int64, error) {
	var avatars []int64
	if raw, ok := tables["tenant_member"]; ok {
		members, err := decodeRestoreRows(raw)
		if err != nil {
			return nil, err
		}
		for _, member := range members {
			if id := restoreInt64(member["avatar_attachment_id"]); id > 0 {
				avatars = append(avatars, id)
			}
		}
	}
	for _, table := range consts.MemberTables {
		delete(tables, table)
	}
	return avatars, nil
}

// restoreKeptRows 是一张回滚的表里属于会员、恢复回原租户时保持现状的行：现有的这些行不删，备份里的这些行不写。
// condition 是这些行的条件（列名不带表名），$1 是租户号，args 依次是 $2、$3……
type restoreKeptRows struct {
	condition string
	args      []any
}

// memberAvatarKeptCondition 是会员头像附件的条件：恢复前会员引用的（会员不回滚，头像要还在），和备份里会员引用的
// （注销后清理掉的头像不能随附件表回来）。%[1]s 是附件编号所在的列，%[2]s 是会员表；$2 是备份里会员引用的附件编号数组。
const memberAvatarKeptCondition = `%[1]s IN (SELECT avatar_attachment_id FROM %[2]s WHERE tenant_id = $1 AND avatar_attachment_id IS NOT NULL)
	OR %[1]s = ANY($2::bigint[])`

// memberKeptRows 返回 table 里恢复回原租户时保持现状的会员行，没有时 ok 为 false。backupAvatars 是备份里会员引用的头像附件。
func memberKeptRows(table string, backupAvatars []int64) (restoreKeptRows, bool, error) {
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
		return restoreKeptRows{
			condition: fmt.Sprintf(memberAvatarKeptCondition, column, memberTable),
			args:      []any{postgresBigintArray(backupAvatars)},
		}, true, nil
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

// attachmentChunkUploadTables 是进行中的大文件分片上传（续传记录和已收到的分片），指向存储里还没合并的分片。
// 恢复时不回滚：保留租户当前的记录。
var attachmentChunkUploadTables = []string{"sys_attachment_chunk_upload", "sys_attachment_chunk_part"}

func dropAttachmentChunkUploadRestore(tables map[string]json.RawMessage) {
	for _, table := range attachmentChunkUploadTables {
		delete(tables, table)
	}
}
