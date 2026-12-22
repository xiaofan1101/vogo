package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/tenancy"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

// 流程的恢复：流程定义停用，授权和委托只留角色、管理员都还在的（在暂存表上做，见 rewriteStagedTablesTx），进行中的流程实例和待办取消，
// 并为每个取消的实例追加一条「恢复时取消」的流程事件。实例随业务增长，写回时按批改写（restoreFlowRewrite）；待办写回后用 SQL 改
// （finishRestoredTablesTx）。

// restoreFlowRewrite 是流程实例的按批改写：now 是这次恢复写的取消时间。
type restoreFlowRewrite struct {
	now string
}

func newRestoreFlowRewrite(now time.Time) restoreFlowRewrite {
	return restoreFlowRewrite{now: now.UTC().Format(time.RFC3339Nano)}
}

// rewriteBatch 改写一批流程实例，返回写回的 JSON 数组和要追加的流程事件。
func (f restoreFlowRewrite) rewriteBatch(batch backupRowBatch) (string, []map[string]interface{}, error) {
	rows, err := decodeRestoreRows(json.RawMessage(batch.jsonArray()))
	if err != nil {
		return "", nil, gerror.New("invalid flow backup table flow_instance")
	}
	var events []map[string]interface{}
	for _, row := range rows {
		if event := f.cancelInstance(row); event != nil {
			events = append(events, event)
		}
	}
	raw, err := json.Marshal(rows)
	return string(raw), events, err
}

// cancelInstance 取消进行中的实例，返回为它追加的流程事件；不是进行中的返回 nil。
func (f restoreFlowRewrite) cancelInstance(row map[string]interface{}) map[string]interface{} {
	switch stringFromJSON(row["status"]) {
	case "running", "returned", "blocked":
	default:
		return nil
	}
	row["status"] = "cancelled"
	row["ended_at"] = f.now
	row["resubmit_by"] = nil
	// 系统写的记录：操作人留空（actor_id=0 读出时按查看人的语言显示为「系统」），意见存编码，读出时渲染。流程事件按日志对待，
	// 恢复只追加不删：同一份备份恢复几次，每次各记一条，请求键带上事件编号才不会和上一次的撞。
	eventID := snowflake.GenID()
	return map[string]interface{}{"id": eventID, "tenant_id": row["tenant_id"], "instance_id": row["id"], "task_id": 0, "actor_id": 0, "actor_name": "", "action": "restore_cancelled", "comment": "backup.restore_flow_cancelled", "text_params": map[string]interface{}{}, "request_key": fm.SystemEventKey("restore", stringFromJSON(row["id"]), strconv.FormatInt(eventID, 10)), "request_hash": "", "created_at": f.now}
}

// insertFlowEventsTx 追加取消实例的流程事件。流程事件按日志对待，不删现有的。
func insertFlowEventsTx(ctx context.Context, tx gdb.TX, events []map[string]interface{}) error {
	if len(events) == 0 {
		return nil
	}
	qualified, err := tenancy.TenantQualifiedTable("flow_event")
	if err != nil {
		return err
	}
	raw, err := json.Marshal(events)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %[1]s SELECT * FROM jsonb_populate_recordset(NULL::%[1]s, $1::jsonb)`, qualified), string(raw))
	return err
}

// checkFlowRestoreTx 在写回后核对每个待办指向的流程实例都在：两张表都整表回滚成了备份里的样子，库里的就是备份里的。
func checkFlowRestoreTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	value, err := tx.GetValue(`SELECT EXISTS (SELECT 1 FROM flow_task t WHERE t.tenant_id = $1
		AND NOT EXISTS (SELECT 1 FROM flow_instance i WHERE i.tenant_id = $1 AND i.id = t.instance_id))`, tenantId)
	if err != nil {
		return err
	}
	if value.Bool() {
		return errors.New("flow backup contains orphan flow_task.instance_id")
	}
	return nil
}
