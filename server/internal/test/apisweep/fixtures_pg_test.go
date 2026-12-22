package apisweep

import (
	"os"
	"testing"

	"vogo/internal/test/pgtest"
	"vogo/internal/test/pgtest/pgdsn"
)

// 巡检用数据库属主装卸样例，不能靠 RLS 排除其他租户的同号记录。
func TestSampleDataIsScopedToFixtureTenantsPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	db, err := pgdsn.Open(t.Context(), os.Getenv(pgtest.PostgresDSNEnv), false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	const id = int64(9000000000000000042)
	// 纯数字租户号也可能看起来像保留编号。租户表只应按 vogo_test 精确清理。
	if _, err := tx.Exec("INSERT INTO public.tenant (id, name) VALUES ($1, 'numeric tenant')", id); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"INSERT INTO shared.admin_dept (tenant_id, id, name) VALUES ($1, $2, 'other')",
		"INSERT INTO shared.auth_session_version (tenant_id, principal_id, principal_type) VALUES ($1, $2, 'admin')",
	} {
		if _, err := tx.Exec(stmt, tenant, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{testDataSQL, testDataCleanupSQL} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(string(raw)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		// 仅验证同号数据未被删除还不够。装载时的统计也不能遍历其他租户的分区，
		// 否则这些读锁会一直保留到清理完成，分区多时耗尽默认的共享锁内存。
		var locked string
		err = tx.QueryRow(`SELECT COALESCE(min(c.relname::text), '')
            FROM pg_catalog.pg_locks l JOIN pg_catalog.pg_class c ON c.oid=l.relation
            JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
            WHERE l.pid=pg_backend_pid() AND n.nspname=$1 AND c.relkind='r'
              AND l.mode='AccessShareLock' AND l.granted`, "tenant_"+tenant).Scan(&locked)
		if err != nil || locked != "" {
			t.Fatalf("%s scanned unrelated tenant partition %q: %v", file, locked, err)
		}
	}
	var dept, session, numeric, fixture bool
	err = tx.QueryRow(`SELECT
		EXISTS (SELECT 1 FROM shared.admin_dept WHERE tenant_id=$1 AND id=$2),
		EXISTS (SELECT 1 FROM shared.auth_session_version WHERE tenant_id=$1 AND principal_id=$2),
		EXISTS (SELECT 1 FROM public.tenant WHERE id=$2::bigint::text),
		EXISTS (SELECT 1 FROM public.tenant WHERE id=$3)`, tenant, id, testTenant).Scan(&dept, &session, &numeric, &fixture)
	if err != nil || !dept || !session || !numeric || fixture {
		t.Fatalf("after cleanup: other department=%v, session=%v, numeric tenant=%v, test tenant=%v, err=%v", dept, session, numeric, fixture, err)
	}
}
