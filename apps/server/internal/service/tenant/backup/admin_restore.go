package backup

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"

	systemsession "vogo/internal/service/system/session"
)

// 恢复回原租户时管理员的登录凭据不回滚（2026-12-15 维护人定，账号名同日补入）：两边都有的管理员凭据用恢复前的；只在备份里有、
// 现在已没有的（被永久删除过）用备份里的凭据，但下次登录要改密码；只在现在有的随回滚消失。账号名保持恢复前的值后可能和别的管理员撞上，
// 撞上的换一个账号名（renameCollidingAdmins），记进这次恢复的操作日志，并在管理员行上留下标记（restore_renamed_from、restore_renamed_at），
// 用户列表能按它筛出来。恢复提交后这个租户的全部管理员重新登录。
// admin_user 的每一列都要在下面两个清单之一（admin_restore_test.go 检查），以后加列不归类就失败。

// adminCredentialColumns 是恢复时保持恢复前的值、不写备份里的列和理由：账号名、密码、登录方式、两步验证、登录安全状态。
var adminCredentialColumns = map[string]string{
	"username":               "账号名，登录标识，和密码一起才能登录：回滚成备份里的名字，管理员拿现在的账号名和密码就登不上",
	"password":               "密码哈希",
	"password_history":       "历史密码哈希，防止改回用过的密码",
	"password_changed_at":    "密码修改时间，密码有效期按它算",
	"must_change_password":   "要求下次登录改密码",
	"local_login_enabled":    "本地密码登录开关",
	"identity_source_id":     "企业身份源登录方式",
	"mfa_secret":             "两步验证密钥",
	"mfa_enabled_at":         "两步验证开启时间",
	"mfa_last_used_step":     "两步验证最近用过的时间步，防止重放",
	"mfa_recovery_codes":     "两步验证恢复码",
	"locked_until":           "登录失败锁定",
	"login_failure_reset_at": "登录失败计数重置时间",
	"last_login_at":          "最近登录，是登录记录不是业务数据",
	"restore_renamed_from":   "恢复时自动改名的标记（改名前的账号名）：说的是账号名的来历，跟着账号名保持恢复前的值；这次恢复又改了名时重新写",
	"restore_renamed_at":     "恢复时自动改名的时间，和 restore_renamed_from 一起",
}

// adminRestoredColumns 是照旧回滚到备份里的值的列和理由：账号资料、部门岗位、有效期和状态、个人设置、创建删除记录。
var adminRestoredColumns = map[string]string{
	"id": "编号", "tenant_id": "租户号",
	"real_name": "账号资料", "avatar_attachment_id": "账号资料（头像随附件表回滚）", "email": "账号资料", "phone": "账号资料",
	"gender": "账号资料", "remark": "账号资料", "sort": "排序",
	"dept_id": "部门", "post_ids": "岗位", "valid_from": "账号有效期", "valid_until": "账号有效期", "status": "账号状态",
	"notification_preferences": "个人设置", "lock_screen_preferences": "个人设置", "preferences": "个人设置",
	"inbox_cleared_at": "收件箱清空时间，和随备份回滚的站内信对应",
	"created_by":       "创建记录", "created_at": "创建记录", "updated_by": "修改记录", "updated_at": "修改记录",
	"deleted_by": "删除状态", "deleted_at": "删除状态", "delete_batch_id": "删除状态",
}

// adminSecurityRestoreTables 是恢复时整表保持现状的管理员登录相关表：会话版本（含会员的行，恢复后管理员的再统一换新）
// 和企业身份源一次性的登录票据。
var adminSecurityRestoreTables = []string{"auth_session_version", "admin_identity_ticket"}

func dropAdminSecurityRestore(tables map[string]json.RawMessage) {
	for _, table := range adminSecurityRestoreTables {
		delete(tables, table)
	}
}

// adminRestoreState 是恢复事务里写回之前读出的管理员现状。
type adminRestoreState struct {
	// credentials 是现有管理员的凭据列，另带删除时间 deleted_at（撞名时排谁留着名字用），按编号。
	credentials map[int64]map[string]any
	// both 是两边都有的管理员：他们的企业身份源登录绑定保持现状（见 restoreKeptRowsFor）。
	both []int64
	// renamed 是恢复后账号名撞上、换了账号名的管理员，记进这次恢复的操作日志。
	renamed []adminRename
}

// prepareAdminRestoreTx 读出现有管理员的凭据，改写备份里的管理员行：两边都有的换成恢复前的凭据，只在备份里有的要求下次登录改密码，
// 最后给账号名撞上的换名字。
func prepareAdminRestoreTx(ctx context.Context, tx gdb.TX, tenantId string, tables map[string]json.RawMessage) (adminRestoreState, error) {
	state := adminRestoreState{credentials: map[int64]map[string]any{}}
	columns := make([]string, 0, len(adminCredentialColumns)+2)
	columns = append(columns, "id", "deleted_at")
	for column := range adminCredentialColumns {
		columns = append(columns, column)
	}
	raw, err := queryJSON(tx, fmt.Sprintf(`SELECT COALESCE(json_agg(row_to_json(c)), '[]'::json)::text
		FROM (SELECT %s FROM admin_user WHERE tenant_id = $1) c`, strings.Join(columns, ", ")), tenantId)
	if err != nil {
		return state, err
	}
	current, err := decodeRestoreRows(json.RawMessage(raw))
	if err != nil {
		return state, err
	}
	for _, row := range current {
		state.credentials[restoreInt64(row["id"])] = row
	}
	backupRaw, ok := tables["admin_user"]
	if !ok {
		return state, nil
	}
	rows, err := decodeRestoreRows(backupRaw)
	if err != nil {
		return state, err
	}
	for _, row := range rows {
		id := restoreInt64(row["id"])
		credentials, exists := state.credentials[id]
		if !exists {
			row["must_change_password"] = true
			continue
		}
		state.both = append(state.both, id)
		for column := range adminCredentialColumns {
			row[column] = credentials[column]
		}
	}
	state.renamed = renameCollidingAdmins(rows, state.credentials, time.Now())
	if tables["admin_user"], err = json.Marshal(rows); err != nil {
		return state, err
	}
	return state, nil
}

const (
	// adminRestoredUsernameSuffix 加在恢复时撞名的管理员原账号名后面：看得出是恢复时改的，只有字母和下划线，登录时好输入。
	adminRestoredUsernameSuffix = "_restored"
	// adminUsernameMaxLength 是 admin_user.username 的长度上限（varchar(64)，按字符数）。
	adminUsernameMaxLength = 64
)

// adminRename 是恢复时换了账号名的一个管理员：编号（写成文字，雪花编号在页面上不丢精度）、原账号名、新账号名。
type adminRename struct {
	Id   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

// renameCollidingAdmins 让恢复后没有删除的管理员账号名不重复，比较方式和唯一索引 uk_admin_user_username 一致：只管没删除的，
// 区分大小写（登录也按原样比账号名）。撞上时现在的名字优先：恢复前就在用这个名字的管理员留着，其次是两边都有、恢复前已删除的
// （用的也是现在的名字），最后是只在备份里有的（用的是备份里的名字）；同一档按编号从小到大。后来的换成「原名_restored」，
// 还撞就「原名_restored_2」「原名_restored_3」……，不和恢复后任何管理员（含已删除的）的账号名相同；超过 64 个字符时截短原名。
// 改写 rows 里这些管理员的账号名，写上自动改名的标记（改名前的账号名、renamedAt），返回换了名字的管理员。
func renameCollidingAdmins(rows []map[string]any, current map[int64]map[string]any, renamedAt time.Time) []adminRename {
	taken := make(map[string]bool, len(rows))
	active := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		taken[adminUsername(row)] = true
		if row["deleted_at"] == nil {
			active = append(active, row)
		}
	}
	slices.SortFunc(active, func(a, b map[string]any) int {
		return cmp.Or(cmp.Compare(adminUsernameRank(a, current), adminUsernameRank(b, current)),
			cmp.Compare(restoreInt64(a["id"]), restoreInt64(b["id"])))
	})
	held := make(map[string]bool, len(active))
	var renamed []adminRename
	for _, row := range active {
		name := adminUsername(row)
		if !held[name] {
			held[name] = true
			continue
		}
		next := freeRestoredAdminUsername(name, taken)
		taken[next], held[next] = true, true
		row["username"] = next
		row["restore_renamed_from"], row["restore_renamed_at"] = name, renamedAt.UTC().Format(time.RFC3339Nano)
		renamed = append(renamed, adminRename{Id: strconv.FormatInt(restoreInt64(row["id"]), 10), From: name, To: next})
	}
	return renamed
}

// adminUsernameRank 是撞名时谁留着名字的先后，小的优先：0 恢复前在用，1 两边都有、恢复前已删除，2 只在备份里有。
func adminUsernameRank(row map[string]any, current map[int64]map[string]any) int {
	before, exists := current[restoreInt64(row["id"])]
	switch {
	case !exists:
		return 2
	case before["deleted_at"] != nil:
		return 1
	}
	return 0
}

// freeRestoredAdminUsername 返回第一个没被占的「原名_restored」「原名_restored_2」……，原名太长时截短，总长不超过 64 个字符。
func freeRestoredAdminUsername(name string, taken map[string]bool) string {
	for n := 1; ; n++ {
		suffix := adminRestoredUsernameSuffix
		if n > 1 {
			suffix += "_" + strconv.Itoa(n)
		}
		base := []rune(name)
		if keep := adminUsernameMaxLength - utf8.RuneCountInString(suffix); len(base) > keep {
			base = base[:keep]
		}
		if candidate := string(base) + suffix; !taken[candidate] {
			return candidate
		}
	}
}

func adminUsername(row map[string]any) string {
	name, _ := row["username"].(string)
	return name
}

// expireAdminSessionsTx 给恢复前、恢复后的全部管理员换新会话版本：恢复前签发的登录全部失效，要重新登录（和踢下线一样）。
// 返回这些管理员，提交后清掉他们的在线会话缓存。
func expireAdminSessionsTx(ctx context.Context, tx gdb.TX, tenantId string, before map[int64]map[string]any) ([]int64, error) {
	var restored []int64
	if err := scanJSONTx(tx, &restored, `SELECT COALESCE(json_agg(id), '[]'::json)::text FROM admin_user WHERE tenant_id = $1`, tenantId); err != nil {
		return nil, err
	}
	admins := restored
	for id := range before {
		if !slices.Contains(restored, id) {
			admins = append(admins, id)
		}
	}
	for _, id := range admins {
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, id); err != nil {
			return nil, err
		}
	}
	return admins, nil
}
