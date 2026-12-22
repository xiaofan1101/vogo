package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/snowflake"
)

// memberRestoreSkip 是一条跳过明细：整个会员跳过时 Column 为空。
type memberRestoreSkip struct {
	MemberId string `json:"memberId"`
	Column   string `json:"column"`
	Reason   string `json:"reason"`
}

// memberRestoreBatchResult 是一批会员的处理结果：改回了至少一列的会员数、跳过明细、要清理会话缓存的会员（账号名或状态改了）。
type memberRestoreBatchResult struct {
	restored        int
	skips           []memberRestoreSkip
	sessionsChanged []int64
}

// memberRestoreOperator 是发起恢复的人，写进会员改动的操作日志。
type memberRestoreOperator struct {
	taskId, backupId string
	userId           int64
	username         string
}

// memberRestoreBatchState 是一批会员改回前从库里读出的现状，都在这批的事务里读（会员行加锁）。
type memberRestoreBatchState struct {
	current     map[int64]map[string]any
	phoneLogins map[int64]bool
	liveRefs    map[string]map[int64]bool
	taken       []memberTakenValue
}

// memberTakenValue 是租户里一个会员现在占着的手机号（原样和只留数字、加号的写法）和账号名（小写）。
type memberTakenValue struct {
	Id          int64  `json:"id"`
	Phone       string `json:"phone"`
	PhoneDigits string `json:"phone_digits"`
	Username    string `json:"username"`
}

// applyMemberProfileBatchTx 在租户的数据范围里把一批会员（编号从小到大）的资料列改回备份里的值，逐个会员、逐列判断跳过。
// backupRows 是备份里这些会员的行，没有的会员不在里面。
func applyMemberProfileBatchTx(ctx context.Context, tx gdb.TX, tenantId string, operator memberRestoreOperator, ids []int64, backupRows map[int64]map[string]any) (memberRestoreBatchResult, error) {
	state, err := loadMemberRestoreBatchStateTx(ctx, tx, tenantId, ids, backupRows)
	if err != nil {
		return memberRestoreBatchResult{}, err
	}
	var result memberRestoreBatchResult
	for _, id := range ids {
		changed, skips := planMemberProfileRestore(id, backupRows[id], state)
		result.skips = append(result.skips, skips...)
		if len(changed) == 0 {
			continue
		}
		if err := writeMemberProfileTx(ctx, tx, tenantId, operator, id, changed, state.current[id], backupRows[id]); err != nil {
			return memberRestoreBatchResult{}, err
		}
		result.restored++
		if slices.Contains(changed, "username") || slices.Contains(changed, "status") {
			result.sessionsChanged = append(result.sessionsChanged, id)
		}
		// 这个会员改回的手机号、账号名之后的会员也不能再用。
		state.taken = append(state.taken, memberTakenValue{Id: id, Phone: memberProfileText(backupRows[id]["phone"]),
			PhoneDigits: memberPhoneDigits(memberProfileText(backupRows[id]["phone"])), Username: strings.ToLower(memberProfileText(backupRows[id]["username"]))})
	}
	return result, nil
}

// planMemberProfileRestore 返回一个会员要改回的列和跳过明细。
func planMemberProfileRestore(id int64, backup map[string]any, state memberRestoreBatchState) ([]string, []memberRestoreSkip) {
	memberId := strconv.FormatInt(id, 10)
	skipMember := func(reason string) ([]string, []memberRestoreSkip) {
		return nil, []memberRestoreSkip{{MemberId: memberId, Reason: reason}}
	}
	current, exists := state.current[id]
	switch {
	case backup == nil:
		return skipMember(memberRestoreSkipNotInBackup)
	case !exists:
		return skipMember(memberRestoreSkipMissing)
	case current["anonymized_at"] != nil:
		return skipMember(memberRestoreSkipAnonymized)
	case current["deleted_at"] != nil:
		return skipMember(memberRestoreSkipDeleted)
	}
	var changed []string
	var skips []memberRestoreSkip
	for _, column := range memberProfileColumns {
		value := memberProfileText(backup[column])
		if value == memberProfileText(current[column]) {
			continue
		}
		if reason := memberProfileColumnSkip(id, column, value, state); reason != "" {
			skips = append(skips, memberRestoreSkip{MemberId: memberId, Column: column, Reason: reason})
			continue
		}
		changed = append(changed, column)
	}
	return changed, skips
}

// memberProfileColumnSkip 返回一列不能改回的原因，能改回时返回空字符串。value 是备份里的值，和现在不同。
func memberProfileColumnSkip(id int64, column, value string, state memberRestoreBatchState) string {
	switch column {
	case "phone":
		// 手机号登录方式（tenant_member_phone_identity）和资料里的联系手机号是分开存的：会员现在用手机号登录时不改回，
		// 免得资料里的手机号和登录手机号对不上。
		if state.phoneLogins[id] {
			return memberRestoreSkipPhoneLogin
		}
		if value != "" && memberValueTaken(id, state.taken, func(taken memberTakenValue) bool {
			return taken.Phone == value || taken.PhoneDigits == memberPhoneDigits(value)
		}) {
			return memberRestoreSkipValueTaken
		}
	case "username":
		if memberValueTaken(id, state.taken, func(taken memberTakenValue) bool { return taken.Username == strings.ToLower(value) }) {
			return memberRestoreSkipValueTaken
		}
	case "level_id", "group_id", "avatar_attachment_id":
		ref, _ := strconv.ParseInt(value, 10, 64)
		if ref > 0 && !state.liveRefs[column][ref] {
			return memberRestoreSkipReference
		}
	}
	return ""
}

func memberValueTaken(id int64, taken []memberTakenValue, matches func(memberTakenValue) bool) bool {
	for _, value := range taken {
		if value.Id != id && matches(value) {
			return true
		}
	}
	return false
}

// memberProfileText 把备份和现在的列值写成同一种文字比较：备份文件和现在的行都由 row_to_json 生成，数字保留成 json.Number。
func memberProfileText(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

// memberPhoneDigits 是手机号只留数字和加号的写法，和会员注册、换绑时查重的写法一致（SQL 里用 regexp_replace 去掉别的字符）。
func memberPhoneDigits(phone string) string {
	return strings.Map(func(r rune) rune {
		if r == '+' || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, phone)
}

// loadMemberRestoreBatchStateTx 读出一批会员的现状：锁住会员行，查手机号登录方式、引用的等级分组头像还在不在、手机号和账号名被谁占着。
func loadMemberRestoreBatchStateTx(ctx context.Context, tx gdb.TX, tenantId string, ids []int64, backupRows map[int64]map[string]any) (memberRestoreBatchState, error) {
	state := memberRestoreBatchState{current: map[int64]map[string]any{}, phoneLogins: map[int64]bool{}, liveRefs: map[string]map[int64]bool{}}
	idArray := postgresBigintArray(ids)
	raw, err := queryJSON(tx, `SELECT COALESCE(json_agg(row_to_json(m)), '[]'::json)::text
		FROM (SELECT * FROM tenant_member WHERE tenant_id = $1 AND id = ANY($2::bigint[]) ORDER BY id FOR UPDATE) m`, tenantId, idArray)
	if err != nil {
		return state, err
	}
	rows, err := decodeRestoreRows(json.RawMessage(raw))
	if err != nil {
		return state, err
	}
	for _, row := range rows {
		state.current[restoreInt64(row["id"])] = row
	}
	var phoneLogins []int64
	if err = scanJSONTx(tx, &phoneLogins, `SELECT COALESCE(json_agg(member_id), '[]'::json)::text FROM tenant_member_phone_identity
		WHERE tenant_id = $1 AND member_id = ANY($2::bigint[]) AND status = 'active'`, tenantId, idArray); err != nil {
		return state, err
	}
	for _, id := range phoneLogins {
		state.phoneLogins[id] = true
	}
	for column, table := range memberProfileReferences {
		if state.liveRefs[column], err = liveMemberReferencesTx(tx, tenantId, table, column, backupRows); err != nil {
			return state, err
		}
	}
	phones, usernames := []string{}, []string{}
	for _, row := range backupRows {
		if phone := memberProfileText(row["phone"]); phone != "" {
			phones = append(phones, phone, memberPhoneDigits(phone))
		}
		usernames = append(usernames, strings.ToLower(memberProfileText(row["username"])))
	}
	phonesJSON, _ := json.Marshal(phones)
	usernamesJSON, _ := json.Marshal(usernames)
	err = scanJSONTx(tx, &state.taken, `SELECT COALESCE(json_agg(json_build_object('id', id, 'phone', phone,
			'phone_digits', regexp_replace(phone, '[^+0-9]', '', 'g'), 'username', lower(username))), '[]'::json)::text
		FROM tenant_member WHERE tenant_id = $1 AND released_at IS NULL
		 AND ((phone <> '' AND (phone IN (SELECT jsonb_array_elements_text($2::jsonb))
		       OR regexp_replace(phone, '[^+0-9]', '', 'g') IN (SELECT jsonb_array_elements_text($2::jsonb))))
		   OR lower(username) IN (SELECT jsonb_array_elements_text($3::jsonb)))`, tenantId, string(phonesJSON), string(usernamesJSON))
	return state, err
}

// liveMemberReferencesTx 返回备份里会员引用的记录（等级、分组、头像附件）中现在还在、没有删除的。
func liveMemberReferencesTx(tx gdb.TX, tenantId, table, column string, backupRows map[int64]map[string]any) (map[int64]bool, error) {
	var refs []int64
	for _, row := range backupRows {
		if ref := restoreInt64(row[column]); ref > 0 {
			refs = append(refs, ref)
		}
	}
	live := map[int64]bool{}
	if len(refs) == 0 {
		return live, nil
	}
	var ids []int64
	if err := scanJSONTx(tx, &ids, fmt.Sprintf(`SELECT COALESCE(json_agg(id), '[]'::json)::text FROM %s
		WHERE tenant_id = $1 AND id = ANY($2::bigint[]) AND deleted_at IS NULL`, table), tenantId, postgresBigintArray(refs)); err != nil {
		return nil, err
	}
	for _, id := range ids {
		live[id] = true
	}
	return live, nil
}

func scanJSONTx(tx gdb.TX, target any, sql string, args ...any) error {
	raw, err := queryJSON(tx, sql, args...)
	if err != nil {
		return err
	}
	return decodeRestoreJSON([]byte(raw), target)
}

// writeMemberProfileTx 把一个会员改回的列写回：邮箱改了时清掉邮箱验证，账号名或状态改了时换新会话版本（已登录的会话失效，
// 和后台编辑会员一致），再写一条操作日志记下改前改后。
func writeMemberProfileTx(ctx context.Context, tx gdb.TX, tenantId string, operator memberRestoreOperator, id int64, changed []string, current, backup map[string]any) error {
	sets := make([]string, 0, len(changed)+3)
	values, before, after := map[string]any{}, map[string]any{}, map[string]any{}
	for _, column := range changed {
		sets = append(sets, fmt.Sprintf("%s = r.%s", column, column))
		values[column], before[column], after[column] = backup[column], current[column], backup[column]
	}
	if slices.Contains(changed, "email") {
		sets = append(sets, "email_verified_at = NULL")
	}
	sets = append(sets, "updated_by = $3", "updated_at = NOW()")
	valuesJSON, err := json.Marshal(values)
	if err != nil {
		return err
	}
	if err := pgmodel.RequireOne(tx.ExecContext(ctx, fmt.Sprintf(`UPDATE tenant_member SET %s
		FROM jsonb_populate_record(NULL::tenant_member, $4::jsonb) r WHERE tenant_member.tenant_id = $1 AND tenant_member.id = $2`,
		strings.Join(sets, ", ")), tenantId, id, operator.userId, string(valuesJSON))); err != nil {
		return err
	}
	if slices.Contains(changed, "username") || slices.Contains(changed, "status") {
		if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id); err != nil {
			return err
		}
	}
	return recordMemberProfileRestoreTx(ctx, tx, tenantId, operator, id, before, after)
}

// recordMemberProfileRestoreTx 在会员所在租户的操作日志里记一条「会员管理 - 从备份恢复资料」：发起人、任务和备份编号、
// 改回的列改前改后。和会员的改动在同一事务里写，改了就一定有日志。
func recordMemberProfileRestoreTx(ctx context.Context, tx gdb.TX, tenantId string, operator memberRestoreOperator, id int64, before, after map[string]any) error {
	memberId := strconv.FormatInt(id, 10)
	request, err := json.Marshal(map[string]string{"taskId": operator.taskId, "backupId": operator.backupId, "memberId": memberId})
	if err != nil {
		return err
	}
	title, params := systemauditlog.OperationLogTitle("member", "restore-profile")
	_, err = dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: snowflake.GenID(), TenantId: tenantId, UserId: operator.userId, Username: operator.username,
		Title: title, TextParams: systemauditlog.OperationLogTitleParams(params), Method: "POST", Url: memberRestoreCreateRoute,
		RequestBody: string(request), ChangeDetail: gjson.New([]operlog.Change{operlog.NewChange(memberRestoreLogTarget, "update", memberId, before, after)}),
		TargetType: memberRestoreLogTarget, TargetIds: gjson.New([]string{memberId}), Status: 1, FinishedAt: gtime.Now()}).Insert()
	return err
}
