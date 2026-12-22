package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/tenancy"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// stageRows 在事务里给暂存表逐行写入（只写 JSON 里给出的列，其余取默认值）。
func stageRows(ctx context.Context, tx gdb.TX, table, rows string) error {
	qualified, err := tenancy.TenantQualifiedTable(table)
	if err != nil {
		return err
	}
	var objects []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rows), &objects); err != nil {
		return err
	}
	for _, object := range objects {
		columns := slices.Sorted(maps.Keys(object))
		row, err := json.Marshal(object)
		if err != nil {
			return err
		}
		list := strings.Join(columns, ", ")
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM json_populate_record(NULL::%s, $1::json)",
			restoreStage(table), list, list, qualified), string(row)); err != nil {
			return err
		}
	}
	return nil
}

// 备份里人员与账号的关联在暂存表上核对，不完整时返回按编码创建的报错（不是服务器内部错误），按顺序报第一项：
// 账号没有对应的人员、同一个账号被两个人员关联、企业登录绑定和人员的账号不一致；关联完整时通过。
func TestEmployeeRestoreLinksAreCheckedOnStagedTablesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("stage_%d", snowflake.GenID()%1_000_000_000)
		if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
			return err
		}
		for _, table := range []string{"admin_user", "admin_employee", "admin_external_identity"} {
			qualified, _ := tenancy.TenantQualifiedTable(table)
			if _, err := tx.ExecContext(ctx, fmt.Sprintf("CREATE TEMP TABLE restore_stage_%s (LIKE %s INCLUDING DEFAULTS) ON COMMIT DROP", table, qualified)); err != nil {
				return err
			}
		}
		cases := []struct {
			want                         string
			users, employees, identities string
		}{
			{"backup.restore_user_employee_missing", `[{"id":1,"tenant_id":"{T}","username":"a"}]`, `[]`, `[]`},
			{"backup.restore_employee_user_link_invalid", `[{"id":1,"tenant_id":"{T}","username":"a"}]`,
				`[{"id":3,"tenant_id":"{T}","user_id":1},{"id":4,"tenant_id":"{T}","user_id":1}]`, `[]`},
			{"backup.restore_identity_user_mismatch", `[{"id":1,"tenant_id":"{T}","username":"a"},{"id":2,"tenant_id":"{T}","username":"b"}]`,
				`[{"id":3,"tenant_id":"{T}","user_id":1,"primary_identity_id":5},{"id":4,"tenant_id":"{T}","user_id":2}]`,
				`[{"id":5,"tenant_id":"{T}","source_id":1,"external_id":"x","username":"x","employee_id":3,"user_id":2}]`},
			{"", `[{"id":1,"tenant_id":"{T}","username":"a"}]`, `[{"id":3,"tenant_id":"{T}","user_id":1}]`, `[]`},
		}
		for _, c := range cases {
			for _, table := range []string{"admin_user", "admin_employee", "admin_external_identity"} {
				if _, err := tx.ExecContext(ctx, "DELETE FROM "+restoreStage(table)); err != nil {
					return err
				}
			}
			for table, rows := range map[string]string{"admin_user": c.users, "admin_employee": c.employees, "admin_external_identity": c.identities} {
				if err := stageRows(ctx, tx, table, strings.ReplaceAll(rows, "{T}", tenantID)); err != nil {
					return err
				}
			}
			err := validateEmployeeRestoreLinksTx(ctx, tx)
			if c.want == "" {
				if err != nil {
					return fmt.Errorf("complete links must pass, got %v", err)
				}
				continue
			}
			if e := bizfixture.ExpectClientError(err, c.want); e != nil {
				return e
			}
		}
		return nil
	})
}

// 写回之后核对：没删除的字典数据指向的字典类型要在；不在时整次恢复回滚。
func TestRestoreRejectsDictDataWithoutItsTypePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		tenantID := fmt.Sprintf("dict_%d", snowflake.GenID()%1_000_000_000)
		if err := pgtest.CreateTenantTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_dict_data (id, tenant_id, dict_type, label, value) VALUES ($1, $2, 'gender', 'x', 'x')`,
			snowflake.GenID(), tenantID); err != nil {
			return err
		}
		if err := finishRestoredTablesTx(ctx, tx, tenantID, time.Now()); err == nil {
			return fmt.Errorf("dictionary data whose type is missing must be rejected")
		}
		return nil
	})
}
