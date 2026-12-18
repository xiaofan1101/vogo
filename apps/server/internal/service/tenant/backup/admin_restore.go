package backup

import (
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
// 撞上的换一个账号名（restoreAdminRenamesTx、planAdminRenames），记进这次恢复的操作日志，并在管理员行上留下标记（restore_renamed_from、restore_renamed_at），
// 用户列表能按它筛出来。恢复提交后这个租户的全部管理员重新登录。
// admin_user 的每一列都要在下面两个清单之一（admin_restore_test.go 检查），以后加列不归类就失败。

// adminCredentialColumns 是恢复时保持恢复前的值、不写备份里的列和理由：账号名、密码、登录方式、两步验证、登录安全状态。
var adminCredentialColumns = map[string]string{
	"username":                   "账号名，登录标识，和密码一起才能登录：回滚成备份里的名字，管理员拿现在的账号名和密码就登不上",
	"password":                   "密码哈希",
	"password_history":           "历史密码哈希，防止改回用过的密码",
	"password_changed_at":        "密码修改时间，密码有效期按它算",
	"password_change_request_id": "管理员发起的下次登录改密要求编号",
	"must_change_password":       "要求下次登录改密码",
	"local_login_enabled":        "本地密码登录开关",
	"identity_source_id":         "企业身份源登录方式",
	"mfa_secret":                 "两步验证密钥",
	"mfa_required":               "账号安全状态",
	"email_verified_at":          "账号安全状态",
	"phone_verified_at":          "账号安全状态",
	"mfa_enabled_at":             "两步验证开启时间",
	"mfa_last_used_step":         "两步验证最近用过的时间步，防止重放",
	"mfa_recovery_codes":         "两步验证恢复码",
	"locked_until":               "登录失败锁定",
	"login_failure_reset_at":     "登录失败计数重置时间",
	"last_login_at":              "最近登录，是登录记录不是业务数据",
	"restore_renamed_from":       "恢复时自动改名的标记（改名前的账号名）：说的是账号名的来历，跟着账号名保持恢复前的值；这次恢复又改了名时重新写",
	"restore_renamed_at":         "恢复时自动改名的时间，和 restore_renamed_from 一起",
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

// adminRestoreState 是恢复事务里管理员的处理结果：撞名换了账号名的管理员，记进这次恢复的操作日志。
type adminRestoreState struct {
	renamed []adminRename
}

// prepareAdminRestoreTx 在暂存表上改写备份里的管理员（restoreStage("admin_user")）：先把恢复前的管理员（编号、删除时间、凭据列）存进
// 临时表 restore_admin_current，两边都有的换成恢复前的凭据，只在备份里有的要求下次登录改密码，两边都有的编号存进临时表
// restore_both_admin（他们的企业登录绑定保持现状，见 restoreKeptRowsFor），最后给账号名撞上的换名字。全程在库里做，
// 管理员再多也不进内存，只有撞名的那几行读进 Go。
func prepareAdminRestoreTx(ctx context.Context, tx gdb.TX, tenantId string) (adminRestoreState, error) {
	columns := make([]string, 0, len(adminCredentialColumns))
	for column := range adminCredentialColumns {
		columns = append(columns, column)
	}
	slices.Sort(columns)
	stage := restoreStage("admin_user")
	assignments := make([]string, len(columns))
	for i, column := range columns {
		assignments[i] = fmt.Sprintf("%[1]s = c.%[1]s", column)
	}
	statements := []string{
		fmt.Sprintf(`CREATE TEMP TABLE restore_admin_current ON COMMIT DROP AS SELECT id, deleted_at, %s FROM admin_user WHERE tenant_id = $1`,
			strings.Join(columns, ", ")),
		fmt.Sprintf(`UPDATE %s s SET %s FROM pg_temp.restore_admin_current c WHERE c.id = s.id`, stage, strings.Join(assignments, ", ")),
		fmt.Sprintf(`UPDATE %s s SET must_change_password = true, password_change_request_id = 0 WHERE NOT EXISTS (SELECT 1 FROM pg_temp.restore_admin_current c WHERE c.id = s.id)`, stage),
		fmt.Sprintf(`CREATE TEMP TABLE restore_both_admin ON COMMIT DROP AS SELECT s.id FROM %s s JOIN pg_temp.restore_admin_current c ON c.id = s.id`, stage),
	}
	for i, statement := range statements {
		args := []any{}
		if i == 0 {
			args = append(args, tenantId)
		}
		if _, err := tx.ExecContext(ctx, statement, args...); err != nil {
			return adminRestoreState{}, err
		}
	}
	renamed, err := restoreAdminRenamesTx(ctx, tx, time.Now())
	return adminRestoreState{renamed: renamed}, err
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

// adminRenameCandidate 是一个账号名撞上的、没有删除的管理员：Rank 是谁留着名字的先后，小的优先：0 恢复前在用，1 两边都有、恢复前已删除，
// 2 只在备份里有。
type adminRenameCandidate struct {
	Id       int64  `json:"id"`
	Username string `json:"username"`
	Rank     int    `json:"rank"`
}

// restoreAdminRenamesTx 让恢复后没有删除的管理员账号名不重复，比较方式和唯一索引 uk_admin_user_username 一致：只管没删除的，
// 区分大小写（登录也按原样比账号名）。撞上时现在的名字优先：恢复前就在用这个名字的管理员留着，其次是两边都有、恢复前已删除的
// （用的也是现在的名字），最后是只在备份里有的（用的是备份里的名字）；同一档按编号从小到大。后来的换成「原名_restored」，
// 还撞就「原名_restored_2」「原名_restored_3」……，不和恢复后任何管理员（含已删除的）的账号名相同；超过 64 个字符时截短原名。
// 改写暂存表里这些管理员的账号名，写上自动改名的标记（改名前的账号名、renamedAt），返回换了名字的管理员。
func restoreAdminRenamesTx(ctx context.Context, tx gdb.TX, renamedAt time.Time) ([]adminRename, error) {
	stage := restoreStage("admin_user")
	var candidates []adminRenameCandidate
	if err := tx.GetScan(&candidates, fmt.Sprintf(`SELECT s.id, s.username,
			CASE WHEN c.id IS NULL THEN 2 WHEN c.deleted_at IS NOT NULL THEN 1 ELSE 0 END AS rank
		  FROM %[1]s s LEFT JOIN pg_temp.restore_admin_current c ON c.id = s.id
		 WHERE s.deleted_at IS NULL AND s.username IN (SELECT username FROM %[1]s WHERE deleted_at IS NULL GROUP BY username HAVING COUNT(*) > 1)
		 ORDER BY s.username, rank, s.id`, stage)); err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	// 新名字只会是「…_restored」「…_restored_N」：只读出已经是这种样子的账号名，就知道哪些被占了。
	var existing []string
	if err := tx.GetScan(&existing, fmt.Sprintf(`SELECT username FROM %s WHERE username ~ '_restored(_[0-9]+)?$'`, stage)); err != nil {
		return nil, err
	}
	renamed := planAdminRenames(candidates, existing)
	if len(renamed) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(renamed)
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s s SET username = r."to", restore_renamed_from = r."from", restore_renamed_at = $2
		FROM jsonb_to_recordset($1::jsonb) AS r(id text, "from" text, "to" text) WHERE s.id = r.id::bigint`, stage), string(raw), renamedAt.UTC())
	return renamed, err
}

// planAdminRenames 按顺序（账号名、先后、编号）给撞名的管理员定新名字：每个账号名第一个留着，后面的换成没被占的「原名_restored」……。
// taken 是已经是这种样子的账号名。
func planAdminRenames(candidates []adminRenameCandidate, existing []string) []adminRename {
	taken := make(map[string]bool, len(existing))
	for _, name := range existing {
		taken[name] = true
	}
	var renamed []adminRename
	for i, candidate := range candidates {
		if i == 0 || candidates[i-1].Username != candidate.Username {
			continue
		}
		next := freeRestoredAdminUsername(candidate.Username, taken)
		taken[next] = true
		renamed = append(renamed, adminRename{Id: strconv.FormatInt(candidate.Id, 10), From: candidate.Username, To: next})
	}
	return renamed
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

// expireAdminSessionsTx 给恢复前、恢复后的全部管理员换新会话版本：恢复前签发的登录全部失效，要重新登录（和踢下线一样）。
// 返回这些管理员，提交后清掉他们的在线会话缓存。
func expireAdminSessionsTx(ctx context.Context, tx gdb.TX, tenantId string) ([]int64, error) {
	var admins []int64
	if err := scanJSONTx(tx, &admins, `SELECT COALESCE(json_agg(id), '[]'::json)::text FROM (
		SELECT id FROM admin_user WHERE tenant_id = $1 UNION SELECT id FROM pg_temp.restore_admin_current) a`, tenantId); err != nil {
		return nil, err
	}
	for _, id := range admins {
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, id); err != nil {
			return nil, err
		}
	}
	return admins, nil
}
