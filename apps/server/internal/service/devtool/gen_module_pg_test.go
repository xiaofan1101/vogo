package devtool

import (
	"database/sql/driver"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"vogo/internal/test/pgtest"
)

// generatedModuleLifecycleTest 经 overlay 放进本包的外部测试包（不写进工作区；生成模块的目录在工作区里不存在，测试程序
// 没法在那里运行），用生成的代码在测试库里走一遍：
// 新增后按创建时间区间和「更多筛选」查到它，删除后在回收站里列出，只有查看和恢复权限时不能永久删除、能恢复，恢复后回到列表。
const generatedModuleLifecycleTest = `package devtool_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/hack/contract"
	"vogo/internal/model"
	"vogo/internal/service/gencheck"
	"vogo/internal/service/system/recycle"
	"vogo/internal/test/bizfixture"
)

func TestGeneratedModuleLifecyclePostgres(t *testing.T) {
	// 通过真实的生成路由和权限注册表核对两条写路径，捕获遗漏导入或未绑定的资源。
	spec, err := contract.Generate()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"/api/v1/admin/gencheck/admin_post/create": "gencheck:admin-post:add",
		"/api/v1/admin/gencheck/admin_post/update": "gencheck:admin-post:edit",
	}
	for _, endpoint := range spec.Endpoints {
		if code, ok := want[endpoint.Path]; ok && endpoint.Method == "POST" {
			if code != endpoint.Permission {
				t.Fatalf("%s permission %q, want %q", endpoint.Path, endpoint.Permission, code)
			}
			delete(want, endpoint.Path)
		}
	}
	if len(want) != 0 {
		t.Fatalf("unbound generated routes: %v", want)
	}

	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("gencheck_%d", f.User)
		if err := gencheck.NewAdminPostService().Create(ctx, model.AdminPostCreateInput{Name: name, Code: name, Status: 1}); err != nil {
			return fmt.Errorf("create: %w", err)
		}
		count := func(input model.AdminPostListInput) (int, int64, error) {
			input.Page, input.PageSize, input.Name = 1, 10, name
			output, err := gencheck.NewAdminPostService().List(ctx, input)
			if err != nil {
				return 0, 0, err
			}
			if len(output.Items) != output.Total {
				return 0, 0, fmt.Errorf("items %d differ from total %d", len(output.Items), output.Total)
			}
			if output.Total == 0 {
				return 0, 0, nil
			}
			return output.Total, output.Items[0].Id, nil
		}
		hourAgo, inAnHour := time.Now().Add(-time.Hour).Format(time.RFC3339), time.Now().Add(time.Hour).Format(time.RFC3339)
		total, id, err := count(model.AdminPostListInput{CreatedFrom: hourAgo, CreatedTo: inAnHour})
		if err != nil || total != 1 {
			return fmt.Errorf("created within the range: total=%d err=%v", total, err)
		}
		for _, input := range []model.AdminPostListInput{
			{CreatedFrom: inAnHour},
			{CreatedTo: hourAgo},
			{Filters: ` + "`" + `{"createdBy":"1"}` + "`" + `},
		} {
			if total, _, err := count(input); err != nil || total != 0 {
				return fmt.Errorf("filters %+v must exclude the record: total=%d err=%v", input, total, err)
			}
		}
		if total, _, err := count(model.AdminPostListInput{Filters: fmt.Sprintf(` + "`" + `{"createdBy":"%d","updatedAt":{"from":"%s"}}` + "`" + `, f.Actor, hourAgo)}); err != nil || total != 1 {
			return fmt.Errorf("more filters by creator: total=%d err=%v", total, err)
		}
		if _, _, err := count(model.AdminPostListInput{Filters: ` + "`" + `{"remark":"x"}` + "`" + `}); err == nil {
			return errors.New("a filter outside the list filter catalog was accepted")
		}

		if err := gencheck.NewAdminPostService().Delete(ctx, []int64{id}); err != nil {
			return fmt.Errorf("delete: %w", err)
		}
		if total, _, err := count(model.AdminPostListInput{}); err != nil || total != 0 {
			return fmt.Errorf("the deleted record is still listed: total=%d err=%v", total, err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"gencheck:admin-post:deleted:list", "gencheck:admin-post:deleted:restore"}); err != nil {
			return err
		}
		deleted, err := recycle.New().List(ctx, &model.DeletedDataListInput{Resource: "gencheck:admin-post", Keyword: name, Page: 1, PageSize: 10})
		if err != nil {
			return fmt.Errorf("recycle bin list: %w", err)
		}
		if deleted.Total != 1 || deleted.Items[0].Id != strconv.FormatInt(id, 10) || deleted.Items[0].Values["name"] != name || deleted.Items[0].DeletedBy == "" {
			return fmt.Errorf("recycle bin list = %+v", deleted)
		}
		mutation := &model.DeletedDataMutationInput{Resource: "gencheck:admin-post", Ids: []int64{id}}
		if err := recycle.New().Purge(ctx, mutation); err == nil {
			return errors.New("purge was allowed without the purge permission")
		}
		if err := recycle.New().Restore(ctx, mutation); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
		if total, restored, err := count(model.AdminPostListInput{}); err != nil || total != 1 || restored != id {
			return fmt.Errorf("the restored record is not listed: total=%d err=%v", total, err)
		}
		return nil
	})
}
`

// 生成的模块和手写模块一样接入回收站和列表筛选：生成的 Go 代码和合并后的「更多筛选」目录经 overlay 编进一个测试包，
// 在测试库里走一遍新增、按创建时间区间和「更多筛选」查询、删除、回收站列出、按权限恢复（见 generatedModuleLifecycleTest）。
func TestGeneratedModuleJoinsRecycleBinAndListFiltersPostgres(t *testing.T) {
	artifacts := renderSampleSpecs(t, []driver.Value{"status", "integer", int64(0), "integer", "1", false, "状态", false, ""})
	runGeneratedModuleTest(t, artifacts, "TestGeneratedModuleLifecyclePostgres", generatedModuleLifecycleTest)
}

// runGeneratedModuleTest 把生成的文件和测试源码 source（本包的外部测试包 devtool_test，经 overlay 放进来，不写进工作区；
// 生成模块的目录在工作区里不存在，测试程序没法在那里运行）编进本包的测试，只运行 testName，要求它真正跑过并通过。
func runGeneratedModuleTest(t *testing.T, artifacts []renderedGenerationArtifact, testName, source string) {
	t.Helper()
	pgtest.RequireDB(t)
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool is not on PATH")
	}
	overlayFile, _ := generationOverlay(t, artifacts)
	testFile := filepath.Join(generatorServerRoot(), "internal", "service", "devtool", "generated_module_overlay_pg_test.go")
	if _, err := os.Stat(testFile); !os.IsNotExist(err) {
		t.Fatalf("the overlay must not shadow an existing file %s", testFile)
	}
	backing := filepath.Join(t.TempDir(), "overlay_test.go")
	if err := os.WriteFile(backing, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(overlayFile)
	if err != nil {
		t.Fatal(err)
	}
	var overlay map[string]map[string]string
	if err := json.Unmarshal(raw, &overlay); err != nil {
		t.Fatal(err)
	}
	overlay["Replace"][testFile] = backing
	if raw, err = json.Marshal(overlay); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlayFile, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(goTool, "test", "-v", "-vet=off", "-overlay", overlayFile, "-count=1", "-run", "^"+testName+"$", "./internal/service/devtool")
	cmd.Dir = generatorServerRoot()
	output, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "--- PASS: "+testName) {
		t.Fatalf("%s failed: %v\n%s", testName, err, output)
	}
}

// generatedQueryTest 用生成的 admin_role 模块（renderQuerySampleSpecs，不含假列）在测试库里按每一类查询查三条角色：
// 文字前缀、文字 IN、文字 !=、bigint NOT IN、整数区间（两端包含）、整数 >=、字典单选、布尔（能按 false 查）、时间区间
// （终点不包含，空值不算在区间里），以及格式不对的时间参数报错。
const generatedQueryTest = `package devtool_test

import (
	"context"
	"errors"
	"fmt"
	"time"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/gencheck"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestGeneratedListQueriesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		prefix := fmt.Sprintf("gq%d_", f.User)
		// 取整到秒：数据库按微秒存时间，带纳秒的边界会因舍入落在记录的哪一边不确定。
		now := time.Now().Truncate(time.Second)
		ids := map[string]int64{}
		for _, role := range []struct {
			suffix                  string
			sort, dataScope, status int
			validFrom               *gtime.Time
			remark                  string
		}{
			{"a", 1, 1, 1, gtime.New(now.Add(-2 * time.Hour)), "x"},
			{"b", 5, 3, 2, gtime.New(now.Add(2 * time.Hour)), "y"},
			{"c", 9, 4, 1, nil, "x"},
		} {
			id := snowflake.GenID()
			ids[role.suffix] = id
			data := do.AdminRole{Id: id, TenantId: consts.DefaultTenantId, Name: prefix + role.suffix, Code: prefix + role.suffix,
				Sort: role.sort, DataScope: role.dataScope, Status: role.status, Remark: role.remark, CreatedBy: f.Actor}
			if role.validFrom != nil {
				data.ValidFrom = role.validFrom
			}
			if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
				return err
			}
		}
		count := func(input model.AdminRoleListInput) (int, error) {
			input.Page, input.PageSize = 1, 10
			if input.Name == "" {
				input.Name = prefix
			}
			output, err := gencheck.NewAdminRoleService().List(ctx, input)
			if err != nil {
				return 0, err
			}
			return output.Total, nil
		}
		intPtr := func(value int) *int { return &value }
		boolPtr := func(value bool) *bool { return &value }
		for name, test := range map[string]struct {
			input model.AdminRoleListInput
			want  int
		}{
			"prefix":           {model.AdminRoleListInput{}, 3},
			"prefix narrowed":  {model.AdminRoleListInput{Name: prefix + "b"}, 1},
			"text in":          {model.AdminRoleListInput{Code: []string{prefix + "a", prefix + "c"}}, 2},
			"text not equal":   {model.AdminRoleListInput{Remark: "x"}, 1},
			"bigint not in":    {model.AdminRoleListInput{Id: []int64{ids["a"]}}, 2},
			"number range":     {model.AdminRoleListInput{SortFrom: intPtr(5), SortTo: intPtr(9)}, 2},
			"number from only": {model.AdminRoleListInput{SortFrom: intPtr(2)}, 2},
			"number to only":   {model.AdminRoleListInput{SortTo: intPtr(5)}, 2},
			"number at least":  {model.AdminRoleListInput{DataScope: intPtr(3)}, 2},
			"dictionary":       {model.AdminRoleListInput{Status: intPtr(2)}, 1},
			"boolean false":    {model.AdminRoleListInput{IsBuiltin: boolPtr(false)}, 3},
			"boolean true":     {model.AdminRoleListInput{IsBuiltin: boolPtr(true)}, 0},
			"time range":       {model.AdminRoleListInput{ValidFromFrom: now.Add(-3 * time.Hour).Format(time.RFC3339), ValidFromTo: now.Format(time.RFC3339)}, 1},
			"time end exclusive": {model.AdminRoleListInput{ValidFromTo: now.Add(-2 * time.Hour).Format(time.RFC3339)}, 0},
		} {
			got, err := count(test.input)
			if err != nil || got != test.want {
				return fmt.Errorf("%s: total=%d err=%v, want %d", name, got, err, test.want)
			}
		}
		if _, err := count(model.AdminRoleListInput{ValidFromFrom: "yesterday"}); err == nil {
			return errors.New("a malformed time bound was accepted")
		}
		return nil
	})
}
`

// 生成模块的搜索栏每一类查询都真正按条件查库（见 generatedQueryTest）。
func TestGeneratedListQueriesFilterRecordsPostgres(t *testing.T) {
	runGeneratedModuleTest(t, renderQuerySampleSpecs(t, false), "TestGeneratedListQueriesPostgres", generatedQueryTest)
}
