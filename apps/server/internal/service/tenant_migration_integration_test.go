package service

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"vogo/internal/testutil/pgtest"
)

func TestMain(m *testing.M) {
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure PostgreSQL integration database: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	if err = restore(); err != nil {
		fmt.Fprintf(os.Stderr, "restore PostgreSQL integration database configuration: %v\n", err)
		code = 1
	}
	os.Exit(code)
}

func TestEnsureJobCenterSchemaForExistingIsolatedTenant(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	suffix := time.Now().UTC().Format("150405000000")
	tenantId := "it_job_" + suffix
	schemaName := "tenant_" + tenantId
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName))
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant_schema_version WHERE tenant_id=$1", tenantId)
		_, _ = g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenantId)
	}
	cleanup()
	t.Cleanup(cleanup)

	if _, err := g.DB().Exec(ctx, fmt.Sprintf("CREATE SCHEMA %s", schemaName)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `
		INSERT INTO public.tenant(id,name,schema_mode,schema_name,status)
		VALUES($1,$2,'isolated',$3,1)
	`, tenantId, "Job Center Integration", schemaName); err != nil {
		t.Fatal(err)
	}
	if err := TenantMigration().EnsureJobCenterSchema(ctx); err != nil {
		t.Fatal(err)
	}

	for _, table := range tenantJobCenterTables {
		var state struct {
			RowSecurity      bool `json:"relrowsecurity"`
			ForceRowSecurity bool `json:"relforcerowsecurity"`
			PolicyCount      int  `json:"policy_count"`
		}
		if err := g.DB().Ctx(ctx).Raw(`
			SELECT c.relrowsecurity,c.relforcerowsecurity,
			       (SELECT COUNT(*) FROM pg_policies p
			         WHERE p.schemaname=n.nspname AND p.tablename=c.relname
			           AND p.policyname='tenant_isolation_' || c.relname) AS policy_count
			  FROM pg_class c
			  JOIN pg_namespace n ON n.oid=c.relnamespace
			 WHERE n.nspname=$1 AND c.relname=$2
		`, schemaName, table).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if !state.RowSecurity || !state.ForceRowSecurity || state.PolicyCount != 1 {
			t.Fatalf("%s migration state = %#v", table, state)
		}
	}
	var current struct {
		Version string `json:"version"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		"SELECT version FROM public.tenant_schema_version WHERE tenant_id=$1", tenantId,
	).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if current.Version != tenantJobCenterSchemaVersion {
		t.Fatalf("schema version = %q, want %q", current.Version, tenantJobCenterSchemaVersion)
	}
}

func TestEnsureJobCenterBaseSchemaFromLegacyDeploymentIsIdempotent(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	suffix := time.Now().UTC().Format("150405000000")
	publicSchema := "tenant_job_upgrade_public_" + suffix
	sharedSchema := "tenant_job_upgrade_shared_" + suffix
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", publicSchema))
		_, _ = g.DB().Exec(ctx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", sharedSchema))
	}
	cleanup()
	t.Cleanup(cleanup)

	if _, err := g.DB().Exec(ctx, fmt.Sprintf("CREATE SCHEMA %s", publicSchema)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, fmt.Sprintf("CREATE SCHEMA %s", sharedSchema)); err != nil {
		t.Fatal(err)
	}
	if err := createLegacyJobCenterSeedTables(ctx, sharedSchema); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			return TenantMigration().ensureJobCenterBaseSchemaTx(ctx, tx, publicSchema, sharedSchema)
		}); err != nil {
			t.Fatalf("migration run %d failed: %v", i+1, err)
		}
	}

	expectedCheckCounts := map[string]int{
		"job_executor_group":    4,
		"job_agent":             4,
		"job_definition":        9,
		"job_dependency":        3,
		"job_execution":         5,
		"job_execution_shard":   2,
		"job_execution_attempt": 3,
		"job_log_chunk":         3,
		"job_alert_rule":        3,
		"job_alert_event":       3,
	}
	expectedIndexCounts := map[string]int{
		"job_executor_group":    3,
		"job_agent":             5,
		"job_definition":        6,
		"job_dependency":        3,
		"job_execution":         6,
		"job_execution_shard":   4,
		"job_execution_attempt": 5,
		"job_log_chunk":         4,
		"job_alert_rule":        3,
		"job_alert_event":       4,
	}
	for _, table := range tenantJobCenterTables {
		var state struct {
			CheckCount       int  `json:"check_count"`
			IndexCount       int  `json:"index_count"`
			RowSecurity      bool `json:"relrowsecurity"`
			ForceRowSecurity bool `json:"relforcerowsecurity"`
			PolicyCount      int  `json:"policy_count"`
		}
		if err := g.DB().Ctx(ctx).Raw(`
			SELECT COUNT(DISTINCT con.conname) FILTER (WHERE con.contype='c') AS check_count,
			       COUNT(DISTINCT idx.indexrelid) AS index_count,
			       c.relrowsecurity,c.relforcerowsecurity,
			       (SELECT COUNT(*) FROM pg_policies p
			         WHERE p.schemaname=n.nspname AND p.tablename=c.relname
			           AND p.policyname='tenant_isolation_' || c.relname) AS policy_count
			  FROM pg_class c
			  JOIN pg_namespace n ON n.oid=c.relnamespace
			  LEFT JOIN pg_constraint con ON con.conrelid=c.oid
			  LEFT JOIN pg_index idx ON idx.indrelid=c.oid
			 WHERE n.nspname=$1 AND c.relname=$2
			 GROUP BY c.relrowsecurity,c.relforcerowsecurity,n.nspname,c.relname
		`, sharedSchema, table).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state.CheckCount != expectedCheckCounts[table] || state.IndexCount != expectedIndexCounts[table] ||
			!state.RowSecurity || !state.ForceRowSecurity || state.PolicyCount != 1 {
			t.Fatalf("%s migration state = %#v", table, state)
		}
	}

	for _, table := range []string{"job_agent_identity_locator", "job_trigger_identity_locator"} {
		var state struct {
			CheckCount int `json:"check_count"`
			IndexCount int `json:"index_count"`
		}
		if err := g.DB().Ctx(ctx).Raw(`
			SELECT COUNT(DISTINCT con.conname) FILTER (WHERE con.contype='c') AS check_count,
			       COUNT(DISTINCT idx.indexrelid) AS index_count
			  FROM pg_class c
			  JOIN pg_namespace n ON n.oid=c.relnamespace
			  LEFT JOIN pg_constraint con ON con.conrelid=c.oid
			  LEFT JOIN pg_index idx ON idx.indrelid=c.oid
			 WHERE n.nspname=$1 AND c.relname=$2
		`, publicSchema, table).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state.CheckCount != 1 || state.IndexCount != 2 {
			t.Fatalf("%s migration state = %#v", table, state)
		}
	}

	var menuState struct {
		Count int `json:"count"`
	}
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(
		"SELECT COUNT(*) AS count FROM %s.admin_menu WHERE tenant_id='default' AND id BETWEEN 1400 AND 14051", sharedSchema,
	)).Scan(&menuState); err != nil {
		t.Fatal(err)
	}
	if menuState.Count != len(jobCenterMenus) {
		t.Fatalf("job center menu count = %d, want %d", menuState.Count, len(jobCenterMenus))
	}
	var roleMenuState struct {
		Count int `json:"count"`
	}
	if err := g.DB().Ctx(ctx).Raw(fmt.Sprintf(`
		SELECT COUNT(*) AS count FROM %s.admin_role_menu rm
		JOIN %s.admin_role r ON r.id=rm.role_id AND r.tenant_id=rm.tenant_id
		WHERE rm.tenant_id='default' AND r.code IN ('superadmin','admin')
		  AND rm.menu_id IN (SELECT id FROM %s.admin_menu WHERE name LIKE 'JobCenter%%')
	`, sharedSchema, sharedSchema, sharedSchema)).Scan(&roleMenuState); err != nil {
		t.Fatal(err)
	}
	if roleMenuState.Count != len(jobCenterMenus)*2 {
		t.Fatalf("job center role menu count = %d, want %d", roleMenuState.Count, len(jobCenterMenus)*2)
	}
}

func createLegacyJobCenterSeedTables(ctx context.Context, schemaName string) error {
	_, err := g.DB().Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s.admin_menu (
			id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL, pid bigint, level smallint,
			tree_path varchar(255), name varchar(64) NOT NULL, title varchar(64) NOT NULL,
			path varchar(255), component varchar(255), icon varchar(128), type smallint,
			auth_code varchar(128), redirect varchar(255), hide_in_menu boolean, affix_tab boolean,
			status smallint, sort integer, remark text, created_by bigint, updated_by bigint,
			deleted_by bigint, created_at timestamptz, updated_at timestamptz, deleted_at timestamptz
		);
		CREATE TABLE %s.admin_role (
			id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL, code varchar(64) NOT NULL,
			deleted_at timestamptz
		);
		CREATE TABLE %s.admin_role_menu (
			id bigint PRIMARY KEY, tenant_id varchar(32) NOT NULL, role_id bigint NOT NULL,
			menu_id bigint NOT NULL, created_at timestamptz DEFAULT now(),
			UNIQUE (tenant_id, role_id, menu_id)
		);
		INSERT INTO %s.admin_role(id,tenant_id,code)
		VALUES (101,'default','superadmin'),(202,'default','admin');
	`, schemaName, schemaName, schemaName, schemaName))
	return err
}
