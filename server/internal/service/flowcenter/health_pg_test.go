package flowcenter

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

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
		// 总数是问题数，不算正常的定义。
		if total != 2 {
			return fmt.Errorf("the definitions view counted %d issues for the keyword, want 2", total)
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

// 体检查的是正在使用的发布版，草稿也查：发布版的审批人停用、草稿已换人但没发布时仍要报；反过来只有草稿有问题时说明是草稿。
// 审批人账号有效但没有「办理流程任务」权限、角色里没有能办理的成员也要报，流程走到那里会停住。
func TestDefinitionHealthChecksThePublishedVersionAndPermissionsPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		prefix := fmt.Sprintf("发布版体检%d", snowflake.GenID())
		emptyRole, e := newRoleTx(ctx, tx, f.outsider)
		if e != nil {
			return e
		}
		publish := func(name string, step fm.Step) (int64, error) {
			id, e := publishSteps(ctx, f, nil, []fm.Step{step})
			if e != nil {
				return 0, e
			}
			return id, editDefinition(ctx, id, func(in *fm.DefinitionUpdateInput) { in.Name = prefix + name })
		}
		draftFixed, e := publish("草稿已换人", named("审批", approvalBy("approve", f.second)))
		if e != nil {
			return e
		}
		draftBroken, e := publish("草稿有问题", named("审批", approvalBy("approve", f.actor)))
		if e != nil {
			return e
		}
		for id, approver := range map[int64]int64{draftFixed: f.actor, draftBroken: f.second} {
			if e = editDefinition(ctx, id, func(in *fm.DefinitionUpdateInput) { in.Config.Steps[0].UserIDs = []string{fmt.Sprint(approver)} }); e != nil {
				return e
			}
		}
		noPermission, e := publish("没有权限", named("初审", approvalBy("first", f.reviewer)))
		if e != nil {
			return e
		}
		noMember, e := publish("角色办不了", named("复审", approvalByRole("second", emptyRole)))
		if e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		if e = dropRoleTx(ctx, tx, f, f.reviewer); e != nil {
			return e
		}

		issues, _, e := New().Health(ctx, fm.Query{View: "definitions", Keyword: prefix, Page: 1, PageSize: 20})
		if e != nil {
			return e
		}
		got := map[string]string{}
		for _, issue := range issues {
			got[issue.ID] += issue.Message
		}
		noHandler := func(step string) string {
			return "当前发布版：「" + step + "」没有能办理的人，请检查处理人有没有办理流程任务的权限、角色里有没有成员"
		}
		want := map[string]string{
			strconv.FormatInt(draftFixed, 10):   "当前发布版：配置引用了已失效的用户或角色",
			strconv.FormatInt(draftBroken, 10):  "草稿：配置引用了已失效的用户或角色",
			strconv.FormatInt(noPermission, 10): noHandler("初审"),
			strconv.FormatInt(noMember, 10):     noHandler("复审"),
		}
		if !maps.Equal(got, want) {
			return fmt.Errorf("definition issues = %v, want %v", got, want)
		}
		return nil
	})
}

// 「运行」视图说明每个实例的问题：阻塞的写出这次阻塞的真实原因，超时、处理人停用、处理人没有办理权限各报各的；
// 抄送没人看不影响流程，不算问题；正常的实例不报。
func TestRuntimeHealthExplainsEachInstancePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		skipped := named("大额审批", approvalBy("large", f.reviewer))
		skipped.Condition = &fm.Condition{Field: "amount", Operator: "gt", Value: "100"}
		unmatched, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}}, []fm.Step{skipped})
		if e != nil {
			return e
		}
		if e = allowViewTx(ctx, tx, f.outsider); e != nil {
			return e
		}
		both, e := publishSteps(ctx, f, nil, []fm.Step{ccTo(f.outsider), named("审批", approvalBy("approve", f.reviewer, f.second))})
		if e != nil {
			return e
		}
		blocked, e := startWith(ctx, unmatched, map[string]any{"amount": 1})
		if e != nil {
			return e
		}
		healthy, e := startWith(ctx, both, map[string]any{})
		if e != nil {
			return e
		}
		late, e := startWith(ctx, both, map[string]any{})
		if e != nil {
			return e
		}
		if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: late, Kind: "approval"}).Data(do.FlowTask{DueAt: gtime.New(time.Now().Add(-time.Hour))}).Update(); e != nil {
			return e
		}
		check := func(want map[int64]string) error {
			issues, _, e := New().Health(ctx, fm.Query{View: "runtime", Keyword: "安全回归", Page: 1, PageSize: 100})
			if e != nil {
				return e
			}
			got := map[int64]string{}
			for _, issue := range issues {
				id, e := strconv.ParseInt(issue.ID, 10, 64)
				if e != nil {
					return e
				}
				got[id] = issue.Message
			}
			if !maps.Equal(got, want) {
				return fmt.Errorf("runtime issues = %v, want %v", got, want)
			}
			return nil
		}
		const noMatch, overdue = "流程已停住，处理后重试或终止。原因：表单没有命中任何审批节点", "2个任务已超时"
		if e = setUserStatusTx(ctx, tx, f.outsider, userDisabled); e != nil {
			return e
		}
		if e = check(map[int64]string{blocked: noMatch, late: overdue}); e != nil {
			return e
		}

		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		if e = dropRoleTx(ctx, tx, f, f.reviewer); e != nil {
			return e
		}
		const people = "处理人账号已失效，请在流程详情里改派，或恢复账号；有处理人没有办理流程任务的权限，请给他授权，或在流程详情里改派"
		return check(map[int64]string{blocked: noMatch, late: overdue + "；" + people, healthy: people})
	})
}

// 启用、已发布但没有有效的可发起角色时，谁也发起不了，要报出来；停用的流程本来就不让发起，不报。
func TestDefinitionHealthReportsMissingLaunchRolesPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		prefix := fmt.Sprintf("可发起角色%d", snowflake.GenID())
		role, e := newRoleTx(ctx, tx)
		if e != nil {
			return e
		}
		want := map[string]string{}
		for _, c := range []struct {
			name    string
			roles   []string
			enabled bool
			problem bool
		}{
			{"有两个角色一个失效", []string{fmt.Sprint(f.role), fmt.Sprint(role)}, true, false},
			{"没选角色", nil, true, true},
			{"角色失效", []string{fmt.Sprint(role)}, true, true},
			{"已停用", nil, false, false},
		} {
			id, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("approve", f.reviewer)})
			if e != nil {
				return e
			}
			if e = editDefinition(ctx, id, func(in *fm.DefinitionUpdateInput) {
				in.Name, in.RoleIDs, in.Enabled = prefix+c.name, c.roles, c.enabled
			}); e != nil {
				return e
			}
			if c.problem {
				want[prefix+c.name] = "launchRoles 没有有效的可发起角色，谁也发起不了，请在基本信息里选择角色"
			}
		}
		if e = one(dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Id: role}).Data(do.AdminRole{Status: 2}).Update()); e != nil {
			return e
		}
		issues, total, e := New().Health(ctx, fm.Query{View: "definitions", Keyword: prefix})
		if e != nil {
			return e
		}
		got := map[string]string{}
		for _, issue := range issues {
			got[issue.Name] = issue.Kind + " " + issue.Message
		}
		if total != len(want) || !maps.Equal(got, want) {
			return fmt.Errorf("total=%d issues = %v, want %v", total, got, want)
		}
		return nil
	})
}

// 退回后发起人离职，没有人能重新提交、撤回，流程会一直挂着：体检要报；发起人还在的退回是正常等待，不报。
func TestRuntimeHealthReportsReturnedFlowsWithoutAnInitiatorPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("approve", f.reviewer)})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{})
		if e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.reviewer, "return"); e != nil {
			return e
		}
		expect := func(step string, reported bool) error {
			issues, total, e := New().Health(asUser(ctx, f.second), fm.Query{View: "runtime", Keyword: "安全回归"})
			if e != nil {
				return e
			}
			if !reported && total == 0 && len(issues) == 0 {
				return nil
			}
			if reported && total == 1 && len(issues) == 1 && issues[0].ID == strconv.FormatInt(instance, 10) &&
				issues[0].Message == "已退回，但发起人账号已失效，不会再重新提交，请终止，或恢复他的账号" {
				return nil
			}
			return fmt.Errorf("%s: total=%d issues=%+v, want reported=%v", step, total, issues, reported)
		}
		if e = expect("initiator still active", false); e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.actor, userDisabled); e != nil {
			return e
		}
		return expect("initiator disabled", true)
	})
}

// 体检只列有问题的：有问题的流程定义排在 120 个正常的后面，也直接出现在第一页，总数是问题数。以前按受检对象分页，要一页页翻
// 才找得到。定义分批读（healthBatch），问题在第二批里也不能漏。
func TestDefinitionHealthListsOnlyProblemsPostgres(t *testing.T) {
	const healthyBefore = healthBatch + 20
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		prefix := fmt.Sprintf("只列问题%d", snowflake.GenID())
		id, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("approve", f.reviewer)})
		if e != nil {
			return e
		}
		// 复制出来的编号都比 id 小，排在它前面。
		if _, e = tx.ExecContext(ctx, `INSERT INTO flow_definition (id, tenant_id, code, name, enabled, draft, published_version_id, created_by, updated_by)
			SELECT first.id - g, d.tenant_id, d.code || '_' || g, $1 || g, true, d.draft, d.published_version_id, d.created_by, d.updated_by
			FROM flow_definition d, (SELECT min(id) AS id FROM flow_definition WHERE tenant_id = 'default') first, generate_series(1, $2::int) g
			WHERE d.tenant_id = 'default' AND d.id = $3`, prefix, healthyBefore, id); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO flow_definition_role (id, tenant_id, definition_id, role_id)
			SELECT id, tenant_id, id, $1 FROM flow_definition WHERE tenant_id = 'default' AND name LIKE $2 || '%'`, f.role, prefix); e != nil {
			return e
		}
		if e = editDefinition(ctx, id, func(in *fm.DefinitionUpdateInput) {
			in.Name, in.Config.Steps[0].UserIDs = prefix+"有问题", []string{fmt.Sprint(f.second)}
		}); e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.second, userDisabled); e != nil {
			return e
		}
		for page, want := range map[int]int{1: 1, 2: 0} {
			issues, total, e := New().Health(ctx, fm.Query{View: "definitions", Keyword: prefix, Page: page, PageSize: 10})
			if e != nil {
				return e
			}
			if total != 1 || len(issues) != want || (want == 1 && issues[0].ID != strconv.FormatInt(id, 10)) {
				return fmt.Errorf("page %d: total=%d issues=%+v, want total 1 and %d items", page, total, issues, want)
			}
		}
		return nil
	})
}

// 流程体检的「运行」视图只数有问题的实例（这里是进行中却没有待办的、已阻塞的）：正常的、已结束的不算，只数操作人数据范围内的，
// 关键字不区分大小写；全部数据、本部门、只看本人三种范围，实例这一边都只读 flow_instance_active_idx。逐行回表核对标题和部门时，
// 100 万个实例的租户等于把表读一遍（数据不在内存里时要 2 秒上下）。
func TestRuntimeHealthCountsProblemInstancesFromTheIndexPostgres(t *testing.T) {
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
		// 有待办、没超时的正常实例，标题也带关键字。
		if _, e = New().StartInstance(ctx, fm.StartInput{DefinitionID: definition, Title: keyword, RequestKey: fmt.Sprintf("request_%d", snowflake.GenID()), Priority: "normal", FormData: map[string]any{"amount": 1}}); e != nil {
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
				return fmt.Errorf("%s: counted %d problem instances for the keyword, want %d", c.name, total, c.want)
			}
			// 问题都处理掉后停在后面的页上：这一页是空的，总数仍要准。
			empty, beyond, e := New().Health(c.ctx, fm.Query{View: "runtime", Keyword: keyword, Page: 9, PageSize: 20})
			if e != nil {
				return e
			}
			if len(empty) != 0 || beyond != c.want {
				return fmt.Errorf("%s: a page past the end returned %d issues and total %d, want 0 and %d", c.name, len(empty), beyond, c.want)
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

// runtimeHealthCountTx 按关键字查「运行」视图，返回总数和找问题、数总数的那条语句的执行计划。
func runtimeHealthCountTx(ctx context.Context, tx gdb.TX, keyword string) (total int, plan string, err error) {
	statements, err := gdb.CatchSQL(ctx, func(ctx context.Context) (e error) {
		_, total, e = New().Health(ctx, fm.Query{View: "runtime", Keyword: keyword, Page: 1, PageSize: 20})
		return e
	})
	if err != nil {
		return 0, "", err
	}
	index := slices.IndexFunc(statements, func(s string) bool {
		return strings.Contains(s, "OVER()") && strings.Contains(s, "flow_instance")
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
