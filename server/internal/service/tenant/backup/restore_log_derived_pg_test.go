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

// 调用日志恢复时保持现状，按它累加的每日用量也要保持现状：回到备份时，备份之后的调用在日志里查得到、用量里却没有。
func TestRestoreKeepsAPIUsageInStepWithCallLogsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("restore_use_%d", snowflake.GenID()%1_000_000_000)
		if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		insertCalls := func(count int) error {
			if _, err := tx.ExecContext(ctx, `INSERT INTO open_api_call_log (id,tenant_id,app_id,api_code,result)
				SELECT $2::bigint+g,$1,1,'job','ok' FROM generate_series(1,$3::int) g`, tenantID, snowflake.GenID(), count); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO open_api_usage_daily (id,tenant_id,stat_date,app_id,api_code,total,ok) VALUES ($2,$1,CURRENT_DATE,1,'job',$3,$3)
				ON CONFLICT (tenant_id, stat_date, app_id, api_code) DO UPDATE SET total=open_api_usage_daily.total+EXCLUDED.total, ok=open_api_usage_daily.ok+EXCLUDED.ok`,
				tenantID, snowflake.GenID(), count)
			return err
		}
		if err := insertCalls(10); err != nil {
			return err
		}
		tables := []archiveFixtureTable{{schema: "shared", name: "open_api_usage_daily"}, {schema: "shared", name: "open_api_call_log"}}
		for i, table := range tables {
			records, err := tx.GetAll(fmt.Sprintf(`SELECT row_to_json(t)::text AS row FROM %s t WHERE tenant_id=$1`, table.name), tenantID)
			if err != nil {
				return err
			}
			for _, record := range records {
				tables[i].rows = append(tables[i].rows, record["row"].Bytes())
			}
		}
		if err := insertCalls(15); err != nil {
			return err
		}

		archive, err := openBackupArchive(writeArchiveFixture(t, tenantID, tables), tenantID)
		if err != nil {
			return err
		}
		defer archive.Close()
		write := tenantRestoreWrite{tenantId: tenantID, source: tenantRestoreSource{archive: archive}, flow: newRestoreFlowRewrite(time.Now())}
		if err := restoreTenantTablesTx(ctx, tx, write); err != nil {
			return err
		}

		logged, err := tx.GetValue(`SELECT count(*) FROM open_api_call_log WHERE tenant_id=$1`, tenantID)
		if err != nil {
			return err
		}
		counted, err := tx.GetValue(`SELECT sum(total) FROM open_api_usage_daily WHERE tenant_id=$1`, tenantID)
		if err != nil {
			return err
		}
		if logged.Int() != 25 || counted.Int() != 25 {
			return fmt.Errorf("after the restore: %d call logs, usage total %d; want both to keep the 25 calls", logged.Int(), counted.Int())
		}
		return nil
	})
}
