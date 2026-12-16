package backup

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/tenancy"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 恢复不删日志：日志表（流程事件）整表保持现状，备份里的不写回，恢复时系统新写的记录（备份里在途的流程实例被取消时写的流程事件）
// 只追加，租户现有的流程事件都还在。同一份备份恢复两次，每次各追加一条取消事件。
func TestRestoreOnlyAppendsToLogTablesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("restore_log_%d", snowflake.GenID()%1_000_000_000)
		if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		existing, appended, backupEvent := snowflake.GenID(), snowflake.GenID(), snowflake.GenID() // appended 是备份里在途的流程实例
		if _, err := tx.ExecContext(ctx, `INSERT INTO flow_event (id,tenant_id,instance_id,action,request_key) VALUES ($1,$2,1,'approve',$3)`,
			existing, tenantID, fmt.Sprintf("existing-%d", existing)); err != nil {
			return err
		}
		// 备份里的流程实例行：先按表的默认值插入一行取出 row_to_json（和备份写出的一样带全部列），写回会先删掉它再按备份插入。
		if _, err := tx.ExecContext(ctx, `INSERT INTO flow_instance (id,tenant_id,definition_id,version_id,version,flow_name,number,title,
				initiator_id,initiator_name,request_key,request_hash,form_data,config_snapshot,status)
			VALUES ($1,$2,1,1,1,'请假',$3,'请假',1,'甲',$3,'','{}','{}','running')`, appended, tenantID, fmt.Sprintf("F-%d", appended)); err != nil {
			return err
		}
		instance, err := tx.GetValue(`SELECT row_to_json(i)::text FROM flow_instance i WHERE tenant_id=$1 AND id=$2`, tenantID, appended)
		if err != nil {
			return err
		}
		path := writeArchiveFixture(t, tenantID, []archiveFixtureTable{
			{schema: "shared", name: "flow_instance", rows: [][]byte{instance.Bytes()}},
			{schema: "shared", name: "flow_event", rows: [][]byte{[]byte(fmt.Sprintf(`{"id":%d,"tenant_id":%q,"instance_id":%d,"action":"approve","request_key":"backup-%d"}`, backupEvent, tenantID, appended, backupEvent))}},
		})
		archive, err := openBackupArchive(path, tenantID)
		if err != nil {
			return err
		}
		defer archive.Close()
		for range 2 {
			write := tenantRestoreWrite{tenantId: tenantID, source: tenantRestoreSource{archive: archive}, flow: newRestoreFlowRewrite(time.Now())}
			if err := restoreTenantTablesTx(ctx, tx, write); err != nil {
				return err
			}
		}
		var counts struct {
			Existing  int    `json:"existing"`
			Cancelled int    `json:"cancelled"`
			Backup    int    `json:"backup"`
			Status    string `json:"status"`
		}
		if err := tx.GetScan(&counts, `SELECT COUNT(*) FILTER (WHERE id=$2) AS existing,
				COUNT(*) FILTER (WHERE instance_id=$3 AND action='restore_cancelled') AS cancelled,
				COUNT(*) FILTER (WHERE id=$4) AS backup,
				(SELECT status FROM flow_instance WHERE tenant_id=$1 AND id=$3) AS status
			FROM flow_event WHERE tenant_id=$1`, tenantID, existing, appended, backupEvent); err != nil {
			return err
		}
		if counts.Existing != 1 || counts.Cancelled != 2 || counts.Backup != 0 || counts.Status != "cancelled" {
			return fmt.Errorf("restoring twice must keep the tenant's flow event, skip the backup's events and append one cancellation each time, got %+v", counts)
		}
		return nil
	})
}
