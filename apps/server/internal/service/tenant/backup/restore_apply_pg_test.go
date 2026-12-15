package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/tenancy"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 恢复不删日志：日志表只会带着恢复时系统新写的记录进来（备份里在途的流程实例被取消时写的流程事件），写回时只追加，
// 租户现有的流程事件都还在。修复前写回流程事件时先删掉了租户的全部流程事件；取消事件还少了 text_params，备份里有在途的流程实例时
// 恢复直接失败。
func TestRestoreOnlyAppendsToLogTablesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("restore_log_%d", snowflake.GenID()%1_000_000_000)
		if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		existing, appended := snowflake.GenID(), snowflake.GenID() // appended 是备份里在途的流程实例
		if _, err := tx.ExecContext(ctx, `INSERT INTO flow_event (id,tenant_id,instance_id,action,request_key) VALUES ($1,$2,1,'approve',$3)`,
			existing, tenantID, fmt.Sprintf("existing-%d", existing)); err != nil {
			return err
		}
		// 备份里有一个在途的流程实例：prepareFlowRestore 取消它并写一条取消事件，写回时只带着这条事件。同一份备份恢复两次。
		for range 2 {
			backupTables := map[string]json.RawMessage{"flow_instance": json.RawMessage(fmt.Sprintf(`[{"id":%d,"tenant_id":%q,"status":"running"}]`, appended, tenantID))}
			if err := prepareFlowRestore(backupTables); err != nil {
				return err
			}
			tables := map[string]json.RawMessage{"flow_event": backupTables["flow_event"]}
			if err := restoreTenantTablesTx(ctx, tx, tenantRestoreWrite{tenantId: tenantID, tables: tables}); err != nil {
				return err
			}
		}
		count, err := tx.GetValue(`SELECT COUNT(*) FROM flow_event WHERE tenant_id=$1 AND (id=$2 OR (instance_id=$3 AND action='restore_cancelled'))`, tenantID, existing, appended)
		if err != nil {
			return err
		}
		if count.Int() != 3 {
			return fmt.Errorf("restoring twice must keep the tenant's flow event and append one cancellation each time, got %d of 3", count.Int())
		}
		return nil
	})
}
