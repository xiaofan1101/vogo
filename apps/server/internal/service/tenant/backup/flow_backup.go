package backup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	fm "vogo/internal/model/flowcenter"
	"vogo/internal/snapshot"
	"vogo/utility"
)

func (r *tenantRestoreRewriter) rewriteFlowConfig(table string, row map[string]interface{}) error {
	column := ""
	switch table {
	case "flow_definition":
		column = "draft"
	case "flow_version":
		column = "config"
	case "flow_instance":
		column = "config_snapshot"
	}
	if column == "" {
		return nil
	}
	config := snapshot.RestoreJSONObject(row[column])
	steps, ok := config["steps"].([]interface{})
	if !ok {
		return nil
	}
	for _, entry := range steps {
		step, ok := entry.(map[string]interface{})
		if !ok {
			continue
		}
		for key, parent := range map[string]string{"userIds": "admin_user", "roleIds": "admin_role"} {
			values := snapshot.RestoreStringSlice(step[key])
			for i, id := range values {
				mapped, found := r.lookupReference(parent, id)
				if !found {
					mapped = int64(0)
				}
				values[i] = snapshot.StringFromJSON(mapped)
			}
			step[key] = values
		}
	}
	row[column] = config
	return nil
}
func prepareFlowRestore(tables map[string]json.RawMessage) error {
	rowsByTable := map[string][]map[string]interface{}{}
	ids := map[string]map[string]bool{}
	for _, table := range []string{"flow_definition", "flow_version", "flow_definition_role", "flow_instance", "flow_task", "flow_event", "flow_delegation"} {
		rows := []map[string]interface{}{}
		if raw, ok := tables[table]; ok {
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(&rows); err != nil {
				return fmt.Errorf("invalid flow backup table %s", table)
			}
		}
		rowsByTable[table] = rows
		ids[table] = map[string]bool{}
		for _, row := range rows {
			ids[table][snapshot.StringFromJSON(row["id"])] = true
		}
	}
	// Revocable grants may outlive removed identities. Do not restore invalid
	// grants or collapse several historical assignees onto the same zero key.
	for _, table := range []string{"admin_user", "admin_role"} {
		ids[table] = map[string]bool{}
		if raw, ok := tables[table]; ok {
			rows, err := snapshot.DecodeRestoreRows(raw)
			if err != nil {
				return err
			}
			for _, row := range rows {
				ids[table][snapshot.StringFromJSON(row["id"])] = true
			}
		}
	}
	for table, parents := range map[string]map[string]string{"flow_version": {"definition_id": "flow_definition"}, "flow_definition_role": {"definition_id": "flow_definition"}, "flow_task": {"instance_id": "flow_instance"}, "flow_event": {"instance_id": "flow_instance"}} {
		for _, row := range rowsByTable[table] {
			for column, parent := range parents {
				if !ids[parent][snapshot.StringFromJSON(row[column])] {
					return fmt.Errorf("flow backup contains orphan %s.%s", table, column)
				}
			}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, row := range rowsByTable["flow_definition"] {
		row["enabled"] = false
	}
	grants := rowsByTable["flow_definition_role"][:0]
	for _, row := range rowsByTable["flow_definition_role"] {
		if ids["admin_role"][snapshot.StringFromJSON(row["role_id"])] {
			grants = append(grants, row)
		}
	}
	rowsByTable["flow_definition_role"] = grants
	delegations := rowsByTable["flow_delegation"][:0]
	for _, row := range rowsByTable["flow_delegation"] {
		if !ids["admin_user"][snapshot.StringFromJSON(row["user_id"])] || !ids["admin_user"][snapshot.StringFromJSON(row["delegate_id"])] {
			continue
		}
		row["enabled"] = false
		delegations = append(delegations, row)
	}
	rowsByTable["flow_delegation"] = delegations
	for _, row := range rowsByTable["flow_instance"] {
		switch snapshot.StringFromJSON(row["status"]) {
		case "running", "returned", "blocked":
			row["status"] = "cancelled"
			row["ended_at"] = now
			// 系统写的记录：操作人留空（actor_id=0 读出时按查看人的语言显示为「系统」），意见存编码，读出时渲染。
			rowsByTable["flow_event"] = append(rowsByTable["flow_event"], map[string]interface{}{"id": utility.GenID(), "tenant_id": row["tenant_id"], "instance_id": row["id"], "task_id": 0, "actor_id": 0, "actor_name": "", "action": "restore_cancelled", "comment": "backup.restore_flow_cancelled", "request_key": fm.SystemEventKey("restore", snapshot.StringFromJSON(row["id"])), "request_hash": "", "created_at": now})
		}
	}
	for _, row := range rowsByTable["flow_task"] {
		if !ids["admin_user"][snapshot.StringFromJSON(row["assignee_id"])] {
			id, err := strconv.ParseInt(snapshot.StringFromJSON(row["id"]), 10, 64)
			if err != nil || id <= 0 {
				return fmt.Errorf("invalid flow task backup id")
			}
			// Negative IDs are historical placeholders, never valid user identities.
			row["assignee_id"] = -id
		}
		if snapshot.StringFromJSON(row["status"]) == "pending" {
			row["status"] = "cancelled"
			row["completed_at"] = now
		}
	}
	for table, rows := range rowsByTable {
		if _, ok := tables[table]; !ok && len(rows) == 0 {
			continue
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		tables[table] = raw
	}
	return nil
}
