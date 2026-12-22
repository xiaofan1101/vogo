package tenant

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// defaultMenuChildEnv 让测试在新进程里只做一件事：读平台菜单模板并打印条数。
const defaultMenuChildEnv = "VOGO_TEST_DEFAULT_MENU_CHILD"

// 建租户时读平台租户的菜单当模板。以前这次查询在租户事务外：search_path 找不到 admin_menu，GoFrame 取不到表结构，
// 把租户条件和软删除条件悄悄丢掉，新进程里第一次建租户就读到全部租户的菜单，插入时撞菜单名唯一约束（500）。
// 表结构一旦在别处缓存过就不再出现，所以在新进程里验证：库里有别的租户的菜单时，读到的只有平台租户的。
func TestDefaultMenuSeedRowsReadOnlyThePlatformTenantInAFreshProcessPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	if os.Getenv(defaultMenuChildEnv) == "1" {
		rows, err := Default().getDefaultMenuSeedRows(context.Background())
		fmt.Printf("default menu rows: %d err=%v\n", len(rows), err)
		return
	}
	ctx := context.Background()
	other := pgtest.NewTenant(t)
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.admin_menu
		SELECT (jsonb_populate_record(NULL::shared.admin_menu, to_jsonb(m) || jsonb_build_object('id', $2::bigint, 'tenant_id', $1::text))).*
		  FROM shared.admin_menu m WHERE m.tenant_id = 'default' AND m.deleted_at IS NULL LIMIT 1`, other, snowflake.GenID()); err != nil {
		t.Fatal(err)
	}
	want, err := g.DB().GetValue(ctx, "SELECT count(*) FROM shared.admin_menu WHERE tenant_id = 'default' AND deleted_at IS NULL")
	if err != nil {
		t.Fatal(err)
	}

	child := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1")
	child.Env = append(os.Environ(), defaultMenuChildEnv+"=1")
	output, err := child.CombinedOutput()

	if wantLine := fmt.Sprintf("default menu rows: %d err=<nil>", want.Int()); err != nil || !strings.Contains(string(output), wantLine) {
		t.Fatalf("新进程里读平台菜单模板，想要 %q，实际 err=%v\n%s", wantLine, err, lastLines(string(output), 20))
	}
}

// lastLines 取输出的最后几行（子进程会打很多连库日志）。
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
