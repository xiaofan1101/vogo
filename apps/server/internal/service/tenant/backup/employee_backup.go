package backup

import (
	"encoding/json"

	"vogo/internal/consts"
	"vogo/internal/inputerror"
	"vogo/internal/snapshot"
)

// invalidEmployeeRestore 是备份里人员与账号关联不完整时返回给恢复请求的报错：备份内容有问题，提示平台管理员，
// 不当作服务器内部错误。
func invalidEmployeeRestore(key string) error {
	return inputerror.New(consts.CodeParamInvalid, key)
}

// Restore accepts the current personnel contract. Missing account/person links
// are rejected before any database write instead of being synthesized on restore.
func validateEmployeeRestoreLinks(tables map[string]json.RawMessage) error {
	users, err := snapshot.DecodeRestoreRows(tables["admin_user"])
	if err != nil {
		return err
	}
	employees, err := snapshot.DecodeRestoreRows(tables["admin_employee"])
	if err != nil {
		return err
	}
	identities, err := snapshot.DecodeRestoreRows(tables["admin_external_identity"])
	if err != nil {
		return err
	}
	byEmployee := map[int64]map[string]interface{}{}
	byIdentity := map[int64]map[string]interface{}{}
	byUser := map[int64]bool{}
	linked := map[int64]bool{}
	for _, row := range users {
		byUser[snapshot.RestoreInt64(row["id"])] = true
	}
	for _, row := range identities {
		byIdentity[snapshot.RestoreInt64(row["id"])] = row
	}
	for _, row := range employees {
		byEmployee[snapshot.RestoreInt64(row["id"])] = row
	}
	for _, row := range employees {
		if _, ok := row["user_id"]; !ok {
			return invalidEmployeeRestore("backup.restore_employee_user_link_missing")
		}
		if snapshot.RestoreInt64(row["merged_into_id"]) > 0 {
			continue
		}
		id, userID, primary := snapshot.RestoreInt64(row["id"]), snapshot.RestoreInt64(row["user_id"]), snapshot.RestoreInt64(row["primary_identity_id"])
		if userID > 0 {
			if !byUser[userID] || linked[userID] {
				return invalidEmployeeRestore("backup.restore_employee_user_link_invalid")
			}
			linked[userID] = true
		}
		if primary == 0 {
			if userID == 0 {
				return invalidEmployeeRestore("backup.restore_employee_local_user_missing")
			}
		} else if identity := byIdentity[primary]; identity == nil || snapshot.RestoreInt64(identity["employee_id"]) != id {
			return invalidEmployeeRestore("backup.restore_employee_primary_identity_invalid")
		}
	}
	for id := range byUser {
		if !linked[id] {
			return invalidEmployeeRestore("backup.restore_user_employee_missing")
		}
	}
	for _, row := range identities {
		id := snapshot.RestoreInt64(row["employee_id"])
		if id == 0 {
			continue
		}
		employee := byEmployee[id]
		if employee == nil || snapshot.RestoreInt64(employee["merged_into_id"]) > 0 || snapshot.RestoreInt64(employee["primary_identity_id"]) == 0 {
			return invalidEmployeeRestore("backup.restore_identity_employee_invalid")
		}
		userID := snapshot.RestoreInt64(row["user_id"])
		if userID > 0 && userID != snapshot.RestoreInt64(employee["user_id"]) {
			return invalidEmployeeRestore("backup.restore_identity_user_mismatch")
		}
	}
	return nil
}
