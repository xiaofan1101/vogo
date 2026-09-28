package backup

import (
	"encoding/json"
	"fmt"

	"vogo/internal/snapshot"
)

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
			return fmt.Errorf("备份人员记录缺少当前账号关联字段")
		}
		if snapshot.RestoreInt64(row["merged_into_id"]) > 0 {
			continue
		}
		id, userID, primary := snapshot.RestoreInt64(row["id"]), snapshot.RestoreInt64(row["user_id"]), snapshot.RestoreInt64(row["primary_identity_id"])
		if userID > 0 {
			if !byUser[userID] || linked[userID] {
				return fmt.Errorf("备份人员与后台账号关联无效或重复")
			}
			linked[userID] = true
		}
		if primary == 0 {
			if userID == 0 {
				return fmt.Errorf("备份本地人员缺少后台账号")
			}
		} else if identity := byIdentity[primary]; identity == nil || snapshot.RestoreInt64(identity["employee_id"]) != id {
			return fmt.Errorf("备份人员资料主身份关联无效")
		}
	}
	for id := range byUser {
		if !linked[id] {
			return fmt.Errorf("备份后台账号缺少人员记录")
		}
	}
	for _, row := range identities {
		id := snapshot.RestoreInt64(row["employee_id"])
		if id == 0 {
			continue
		}
		employee := byEmployee[id]
		if employee == nil || snapshot.RestoreInt64(employee["merged_into_id"]) > 0 || snapshot.RestoreInt64(employee["primary_identity_id"]) == 0 {
			return fmt.Errorf("备份目录身份未关联有效目录人员")
		}
		userID := snapshot.RestoreInt64(row["user_id"])
		if userID > 0 && userID != snapshot.RestoreInt64(employee["user_id"]) {
			return fmt.Errorf("备份目录身份与人员账号不一致")
		}
	}
	return nil
}
