package backup

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/tenancy"
	"vogo/internal/testutil/pgtest"
)

// 剔除的列整列不出现；密文配置项和配置发布快照里的密文值置空，其余值原样保留。
func TestDataExportRedactsSecretColumnsAndValues(t *testing.T) {
	users, err := redactDataExportTable("shared.admin_user", json.RawMessage(`[{"id":1,"username":"a","password":"hash","mfa_secret":"s","mfa_recovery_codes":["x"],"email":"a@example.com"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0]["password"] != nil || users[0]["mfa_secret"] != nil || users[0]["mfa_recovery_codes"] != nil || string(users[0]["email"]) != `"a@example.com"` {
		t.Fatalf("secret columns must be removed and business columns kept, got %v", users)
	}
	items, err := redactDataExportTable("shared.config_item", json.RawMessage(`[{"key":"db.password","value":"vogo:e1:cipher","is_secret":true},{"key":"name","value":"plain","is_secret":false}]`))
	if err != nil {
		t.Fatal(err)
	}
	if string(items[0]["value"]) != `""` || string(items[1]["value"]) != `"plain"` {
		t.Fatalf("only secret config values are blanked, got %v", items)
	}
	releases, err := redactDataExportTable("shared.config_release", json.RawMessage(`[{"id":1,"snapshot":{"db.password":{"value":"vogo:e1:cipher","valueType":"secret","secret":true},"name":{"value":"plain","valueType":"string","secret":false}}}]`))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := string(releases[0]["snapshot"])
	if strings.Contains(snapshot, "vogo:e1:") || !strings.Contains(snapshot, `"plain"`) {
		t.Fatalf("secret values in release snapshots must be blanked, got %s", snapshot)
	}
	if rows, err := redactDataExportTable("public.tenant", json.RawMessage(`{"id":"t1","name":"租户"}`)); err != nil || len(rows) != 1 {
		t.Fatalf("the tenant row object must be exported as a one-row array, got %v %v", rows, err)
	}
}

// 守卫：导出范围内每一列，列名像密钥、口令、令牌、哈希、密文的，必须在剔除清单或放行清单（带原因）里；
// 两份清单里不能有已经不存在的列。新增这类列时必须先决定导出时剔除还是保留。
func TestDataExportClassifiesEverySecretLookingColumnPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	ctx := context.Background()
	exported := map[string]bool{"public.tenant": true}
	for _, table := range tenantBackupPublicArrayTables {
		exported["public."+table] = true
	}
	for _, table := range tenancy.TenantScopedTableNames() {
		qualified, err := tenancy.TenantQualifiedTable(table)
		if err != nil {
			t.Fatal(err)
		}
		exported[qualified] = true
	}
	rows, err := g.DB().GetAll(ctx, `SELECT table_schema || '.' || table_name AS qualified, column_name FROM information_schema.columns WHERE table_schema IN ('public','shared')`)
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]bool{}
	var unclassified []string
	for _, row := range rows {
		qualified, column := row["qualified"].String(), row["column_name"].String()
		if !exported[qualified] {
			continue
		}
		columns[qualified+"."+column] = true
		if !tenantDataExportSecretColumnPattern.MatchString(column) {
			continue
		}
		_, stripped := tenantDataExportStrippedColumns[qualified][column]
		_, allowed := tenantDataExportAllowedColumns[qualified][column]
		if !stripped && !allowed {
			unclassified = append(unclassified, qualified+"."+column)
		}
		if stripped && allowed {
			t.Errorf("%s.%s is both stripped and allowed", qualified, column)
		}
	}
	sort.Strings(unclassified)
	if len(unclassified) > 0 {
		t.Fatalf("classify these columns in tenant_data_export_redaction.go (strip or allow with a reason): %v", unclassified)
	}
	for name, classified := range map[string]map[string]map[string]string{"stripped": tenantDataExportStrippedColumns, "allowed": tenantDataExportAllowedColumns} {
		for table, list := range classified {
			for column, reason := range list {
				if !columns[table+"."+column] {
					t.Errorf("%s list names a column that is not exported: %s.%s", name, table, column)
				}
				if strings.TrimSpace(reason) == "" {
					t.Errorf("%s.%s needs a reason", table, column)
				}
			}
		}
	}
}
