package devtool

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 生成的模块把表登记进租户业务表白名单（租户备份、恢复、导出和清理按它处理），白名单又要和初始化 SQL 里启用 RLS 的表一致，
// 所以生成前按初始化 SQL 和数据库目录核对表是不是标准的租户业务表：缺建表语句、RLS、租户隔离策略、tenant_id 非空和索引，
// 或带外键，都拒绝并一次列出缺的项；按标准模板建的表通过。不在 shared schema 的表直接拒绝。
func TestGenerationRequiresAStandardTenantTablePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	standard := fmt.Sprintf("gensetup_%d", snowflake.GenID())
	createStandardTenantTable(t, standard)
	if err := validateGenTableSetup(ctx, "shared", standard); err != nil {
		t.Fatalf("a table built from the standard template was rejected: %v", err)
	}

	bare := fmt.Sprintf("gensetup_bare_%d", snowflake.GenID())
	t.Cleanup(func() {
		if _, err := g.DB().Exec(ctx, "DROP TABLE IF EXISTS shared."+bare); err != nil {
			t.Errorf("drop %s: %v", bare, err)
		}
	})
	if _, err := g.DB().Exec(ctx, "CREATE TABLE shared."+bare+" (id bigint PRIMARY KEY, tenant_id varchar(32), parent_id bigint,"+
		" CONSTRAINT fk_"+bare+"_parent FOREIGN KEY (tenant_id, parent_id) REFERENCES shared."+standard+" (tenant_id, id))"); err != nil {
		t.Fatal(err)
	}
	err := validateGenTableSetup(ctx, "shared", bare)
	message, ok := inputerror.Message(err)
	if !ok || message.Key != "devtool.table_setup_incomplete" || message.Params["table"] != bare {
		t.Fatalf("a bare table must be rejected with devtool.table_setup_incomplete, got %v", err)
	}
	var problems []string
	for _, item := range message.Params["problems"].(i18n.List) {
		problems = append(problems, item.(i18n.Message).Key)
	}
	want := []string{
		"devtool.table_setup.sql_create", "devtool.table_setup.sql_rls", "devtool.table_setup.sql_force_rls", "devtool.table_setup.sql_policy",
		"devtool.table_setup.rls_disabled", "devtool.table_setup.rls_not_forced", "devtool.table_setup.policy_missing",
		"devtool.table_setup.tenant_id_nullable", "devtool.table_setup.tenant_index_missing", "devtool.table_setup.foreign_key",
	}
	if strings.Join(problems, ",") != strings.Join(want, ",") {
		t.Errorf("problems = %v, want %v", problems, want)
	}
	if rendered := i18n.Render(context.Background(), message); !strings.Contains(rendered, "fk_"+bare+"_parent") {
		t.Errorf("the message must name the foreign key, got %q", rendered)
	}

	if message, ok := inputerror.Message(validateGenTableSetup(ctx, "public", standard)); !ok || message.Key != "devtool.table_setup_incomplete" {
		t.Errorf("a table outside the shared schema must be rejected, got %+v", message)
	}
}
