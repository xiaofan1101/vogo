package flowcenter

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

// 流程体检的「定义」视图逐个检查流程定义：启用了却没发布的报 unpublished；节点指定的审批人被停用的报 assignee；
// 正常的定义不报问题；关键字只查名字匹配的定义，不区分大小写。防的是管理员看不出哪些流程发起不了、哪些节点已经没人审批。
func TestDefinitionHealthReportsUnpublishedAndBrokenAssigneesPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		prefix := fmt.Sprintf("OA体检%d", snowflake.GenID())
		save := func(name string, assignee int64) (int64, error) {
			c := validConfig()
			c.Steps[0].AssigneeType = "users"
			c.Steps[0].UserIDs = []string{fmt.Sprint(assignee)}
			return New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: prefix + name, Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
		}
		unpublished, e := save("未发布", f.reviewer)
		if e != nil {
			return e
		}
		broken, e := save("审批人停用", f.second)
		if e != nil {
			return e
		}
		healthy, e := save("正常", f.reviewer)
		if e != nil {
			return e
		}
		for _, id := range []int64{broken, healthy} {
			if e = New().Publish(ctx, id, 1); e != nil {
				return e
			}
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.second}).Data(do.AdminUser{Status: 2}).Update(); e != nil {
			return e
		}

		issues, total, e := New().Health(ctx, fm.Query{View: "definitions", Keyword: strings.ToLower(prefix), Page: 1, PageSize: 20})
		if e != nil {
			return e
		}
		if total != 3 {
			return fmt.Errorf("the definitions view counted %d definitions for the keyword, want 3", total)
		}
		got := map[string]string{}
		for _, issue := range issues {
			got[issue.ID] = issue.Kind
		}
		want := map[string]string{strconv.FormatInt(unpublished, 10): "unpublished", strconv.FormatInt(broken, 10): "assignee"}
		if len(got) != len(want) || got[strconv.FormatInt(unpublished, 10)] != "unpublished" || got[strconv.FormatInt(broken, 10)] != "assignee" {
			return fmt.Errorf("definition issues = %v, want %v and nothing for the healthy definition %d", got, want, healthy)
		}
		return nil
	})
}

// 流程体检的「运行」视图按关键字数运行中、已阻塞的实例：已结束的不算，只数操作人数据范围内的，关键字不区分大小写；全部数据、本部门、
// 只看本人三种范围都只读 flow_instance_active_idx 就能数完。以前索引里没有标题，常见关键字的命中要逐行回表核对，
// 100 万个实例的租户等于把表读一遍（数据不在内存里时要 2 秒上下）。
func TestRuntimeHealthCountsActiveInstancesFromTheIndexPostgres(t *testing.T) {
	const otherDeptRunning, ownRunning, blocked, finished = 20, 5, 10, 3000
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		dept, otherDept := snowflake.GenID(), snowflake.GenID()
		role, e := grantHealthRoleTx(ctx, tx, f.outsider, dept)
		if e != nil {
			return e
		}
		definition, e := makeDefinition(ctx, f, "all")
		if e != nil {
			return e
		}
		seed, e := startFixture(ctx, definition)
		if e != nil {
			return e
		}
		keyword := fmt.Sprintf("OA差旅%d", snowflake.GenID())
		for _, group := range []struct {
			title, status   string
			dept, initiator int64
			count           int
		}{
			{keyword, "running", otherDept, f.actor, otherDeptRunning},
			{keyword, "running", dept, f.outsider, ownRunning},
			{keyword, "blocked", dept, f.actor, blocked},
			{"采购申请", "running", dept, f.actor, 1},
			{keyword, "approved", dept, f.outsider, finished},
		} {
			if e = copyInstancesTx(ctx, tx, seed, group.title, group.status, group.dept, group.initiator, group.count); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, "ANALYZE flow_instance"); e != nil {
			return e
		}
		viewer := bizctx.WithValues(ctx, bizctx.Values{UserID: f.outsider})
		for _, c := range []struct {
			name  string
			ctx   context.Context
			scope int
			want  int
		}{
			{"全部数据", ctx, systemaccess.DataScopeAll, otherDeptRunning + ownRunning + blocked},
			{"本部门", viewer, systemaccess.DataScopeDept, ownRunning + blocked},
			{"只看本人", viewer, systemaccess.DataScopeSelf, ownRunning},
		} {
			if _, e = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Id: role}).Data(do.AdminRole{DataScope: c.scope}).Update(); e != nil {
				return e
			}
			total, plan, e := runtimeHealthCountTx(c.ctx, tx, strings.ToLower(keyword))
			if e != nil {
				return fmt.Errorf("%s: %w", c.name, e)
			}
			if total != c.want {
				return fmt.Errorf("%s: counted %d active instances for the keyword, want %d", c.name, total, c.want)
			}
			if !strings.Contains(plan, "Index Only Scan using flow_instance_active_idx") {
				return fmt.Errorf("%s: the count must be answered from flow_instance_active_idx alone:\n%s", c.name, plan)
			}
		}
		return nil
	})
}

// grantHealthRoleTx 把用户放进部门，给他一个有流程体检权限的角色，返回角色编号。
func grantHealthRoleTx(ctx context.Context, tx gdb.TX, user, dept int64) (int64, error) {
	role := snowflake.GenID()
	menu, e := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: "default", Type: 3, AuthCode: "flow:health"}).Fields("id").Value()
	if e != nil {
		return 0, e
	}
	if menu.Int64() == 0 {
		return 0, errors.New("missing flow health permission menu")
	}
	if _, e = dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: dept, TenantId: "default", Name: fmt.Sprint("flow health ", dept), Pid: 0, TreePath: "0/", Status: 1}).Insert(); e != nil {
		return 0, e
	}
	if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: user}).Data(do.AdminUser{DeptId: dept}).Update(); e != nil {
		return 0, e
	}
	if _, e = dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: "default", Name: "流程体检回归", Code: fmt.Sprint("flow_health_", role), DataScope: systemaccess.DataScopeDept, Status: 1}).Insert(); e != nil {
		return 0, e
	}
	if _, e = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: user, RoleId: role}).Insert(); e != nil {
		return 0, e
	}
	_, e = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: "default", RoleId: role, MenuId: menu.Int64()}).Insert()
	return role, e
}

// copyInstancesTx 照着 seed 复制 count 个流程实例，换上给定的标题、状态、部门和发起人；编号接着现有最大的往后排。
func copyInstancesTx(ctx context.Context, tx gdb.TX, seed int64, title, status string, dept, initiator int64, count int) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO flow_instance (id, tenant_id, definition_id, version_id, version, flow_name, number, title,
		initiator_id, initiator_name, dept_id, request_key, request_hash, status, form_data, config_snapshot, ended_at)
		SELECT last.id + g, tenant_id, definition_id, version_id, version, flow_name, 'copy_' || (last.id + g), $1 || ' ' || g,
			$2, initiator_name, $3, 'copy_' || (last.id + g), request_hash, $4::text, form_data, config_snapshot, CASE WHEN $4::text = 'approved' THEN now() END
		FROM flow_instance seed, (SELECT max(id) AS id FROM flow_instance WHERE tenant_id = 'default') last, generate_series(1, $5::int) g
		WHERE seed.tenant_id = 'default' AND seed.id = $6`,
		title, initiator, dept, status, count, seed)
	return e
}

// runtimeHealthCountTx 按关键字查「运行」视图，返回总数和那条计数语句的执行计划。
func runtimeHealthCountTx(ctx context.Context, tx gdb.TX, keyword string) (total int, plan string, err error) {
	statements, err := gdb.CatchSQL(ctx, func(ctx context.Context) (e error) {
		_, total, e = New().Health(ctx, fm.Query{View: "runtime", Keyword: keyword, Page: 1, PageSize: 20})
		return e
	})
	if err != nil {
		return 0, "", err
	}
	index := slices.IndexFunc(statements, func(s string) bool {
		return strings.HasPrefix(s, "SELECT COUNT(1)") && strings.Contains(s, "flow_instance")
	})
	if index < 0 {
		return 0, "", fmt.Errorf("no instance count among %q", statements)
	}
	rows, err := tx.GetAll("EXPLAIN " + statements[index])
	if err != nil {
		return 0, "", err
	}
	for _, row := range rows {
		plan += row["QUERY PLAN"].String() + "\n"
	}
	return total, plan, nil
}
