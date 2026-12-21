package flowcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

type fixture struct{ actor, reviewer, second, outsider, role int64 }

func withFixture(t *testing.T, fn func(context.Context, gdb.TX, fixture) error) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL")
	}
	rollback := errors.New("rollback flow fixture")
	e := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		if _, e := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id','default',true)"); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, "SET LOCAL search_path TO shared,public"); e != nil {
			return e
		}
		f, e := setupFixtureTx(ctx, tx)
		if e != nil {
			return e
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: "default", UserID: f.actor})
		if e := fn(ctx, tx, f); e != nil {
			return e
		}
		return rollback
	})
	if !errors.Is(e, rollback) {
		t.Fatalf("flow transaction: %v", e)
	}
}
func makeDefinition(ctx context.Context, f fixture, mode string) (int64, error) {
	c := validConfig()
	c.Steps[0].Mode = mode
	c.Steps[0].AssigneeType = "users"
	c.Steps[0].UserIDs = []string{fmt.Sprint(f.reviewer), fmt.Sprint(f.second)}
	id, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: "测试流程", Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
	if e != nil {
		return 0, e
	}
	return id, New().Publish(ctx, id, 1)
}
func startFixture(ctx context.Context, id int64) (int64, error) {
	return New().StartInstance(ctx, fm.StartInput{DefinitionID: id, Title: "申请测试", RequestKey: fmt.Sprintf("request_%d", snowflake.GenID()), Priority: "normal", FormData: map[string]any{"amount": 10000}})
}
func actAs(ctx context.Context, id, user int64, action string) (fm.ActionInput, error) {
	ctx = bizctx.WithValues(ctx, bizctx.Values{UserID: user})
	d, e := New().Detail(ctx, id)
	if e != nil {
		return fm.ActionInput{}, e
	}
	in := fm.ActionInput{ID: id, Revision: d.Instance.Revision, Action: action, Comment: "回归操作", RequestKey: fmt.Sprintf("action_%d", snowflake.GenID())}
	for _, t := range d.Tasks {
		if t.AssigneeID == user && t.Status == "pending" {
			in.TaskID = t.ID
			break
		}
	}
	return in, New().Act(ctx, in)
}
func TestFlowVotingSnapshotIdempotencyPostgres(t *testing.T) {
	for _, mode := range []string{"all", "any"} {
		t.Run(mode, func(t *testing.T) {
			withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
				id, e := makeDefinition(ctx, f, mode)
				if e != nil {
					return e
				}
				in := fm.StartInput{DefinitionID: id, Title: "申请", RequestKey: fmt.Sprintf("start_%d", id), Priority: "normal", FormData: map[string]any{"amount": 10000}}
				first, e := New().StartInstance(ctx, in)
				if e != nil {
					return e
				}
				second, e := New().StartInstance(ctx, in)
				if e != nil {
					return e
				}
				if first != second {
					return errors.New("start was not idempotent")
				}
				d, _, e := New().Definition(ctx, id, false)
				if e != nil {
					return e
				}
				d.Config.Fields[0].Label = "新草稿字段"
				if _, e = New().UpdateDefinition(ctx, fm.DefinitionUpdateInput{ID: id, DefinitionCreateInput: fm.DefinitionCreateInput{Revision: d.Revision, Code: d.Code, Name: d.Name, Enabled: true, Config: d.Config, RoleIDs: d.RoleIDs}}); e != nil {
					return e
				}
				detail, e := New().Detail(ctx, first)
				if e != nil {
					return e
				}
				if detail.Config.Fields[0].Label == "新草稿字段" {
					return errors.New("draft mutated in-flight snapshot")
				}
				req, e := actAs(ctx, first, f.reviewer, "approve")
				if e != nil {
					return e
				}
				if e = New().Act(bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer}), req); e != nil {
					return e
				}
				detail, e = New().Detail(ctx, first)
				if e != nil {
					return e
				}
				want := "running"
				if mode == "any" {
					want = "approved"
				}
				if detail.Instance.Status != want {
					return fmt.Errorf("vote state %s want %s", detail.Instance.Status, want)
				}
				if mode == "all" {
					if _, e = actAs(ctx, first, f.second, "approve"); e != nil {
						return e
					}
					detail, e = New().Detail(ctx, first)
					if e != nil {
						return e
					}
					if detail.Instance.Status != "approved" {
						return errors.New("all votes did not finish")
					}
				}
				outside := bizctx.WithValues(ctx, bizctx.Values{UserID: f.outsider})
				if _, e = New().Detail(outside, first); e == nil {
					return errors.New("unauthorized detail allowed")
				}
				records, total, _, e := New().Instances(ctx, fm.Query{View: "mine", Keyword: "申请", Page: 1, PageSize: 20})
				if e != nil {
					return e
				}
				if total != 1 || len(records) != 1 || records[0].ID != first {
					return fmt.Errorf("list mapping failed: %+v", records)
				}
				return nil
			})
		})
	}
}
func TestFlowReturnResubmitDelegateAndConditionPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		c := validConfig()
		c.Steps[0].AssigneeType = "users"
		c.Steps[0].UserIDs = []string{fmt.Sprint(f.reviewer)}
		c.Steps = append(c.Steps, fm.Step{Key: "extra", Name: "大额会签", Kind: "approval", Mode: "all", AssigneeType: "users", UserIDs: []string{fmt.Sprint(f.reviewer)}, Condition: &fm.Condition{Field: "amount", Operator: "gt", Value: "20000"}})
		c.Steps = append(c.Steps, fm.Step{Key: "copy", Name: "抄送", Kind: "cc", Mode: "all", AssigneeType: "initiator"})
		id, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: "条件流程", Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
		if e != nil {
			return e
		}
		if e = New().Publish(ctx, id, 1); e != nil {
			return e
		}
		dc := bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer})
		if e = New().UpdateDelegation(dc, fm.Delegation{DelegateID: f.second, StartsAt: time.Now().Add(-time.Hour).Format(time.RFC3339), EndsAt: time.Now().Add(time.Hour).Format(time.RFC3339), Enabled: true}); e != nil {
			return e
		}
		instance, e := startFixture(ctx, id)
		if e != nil {
			return e
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if len(d.Tasks) != 1 || d.Tasks[0].AssigneeID != f.second || d.Tasks[0].OriginalUserID != f.reviewer {
			return errors.New("delegation failed")
		}
		if _, e = actAs(ctx, instance, f.second, "return"); e != nil {
			return e
		}
		d, e = New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "returned" {
			return errors.New("return failed")
		}
		if e = New().Act(ctx, fm.ActionInput{ID: instance, Revision: d.Instance.Revision, Action: "resubmit", FormData: map[string]any{"amount": 12000}, RequestKey: fmt.Sprintf("resubmit_%d", instance)}); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.second, "approve"); e != nil {
			return e
		}
		d, e = New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "approved" {
			return errors.New("conditional branch should skip")
		}
		if _, e = actAs(ctx, instance, f.actor, "read"); e != nil {
			return e
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.second}).Data(do.AdminUser{Status: 2}).Update(); e != nil {
			return e
		}
		if e = New().UpdateDelegation(dc, fm.Delegation{Enabled: false, Revision: 1}); e != nil {
			return fmt.Errorf("cannot revoke delegation to inactive account: %w", e)
		}
		return nil
	})
}
func TestFlowPermissionRevocationMissingAssigneeAndLimitsPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := makeDefinition(ctx, f, "all")
		if e != nil {
			return e
		}
		// 流程运行参数在系统配置「流程中心」分组里按租户设置，流程引擎在流程事务里读取。
		if e = systemconfig.New().UpdateSettings(ctx, model.ConfigUpdateInput{Values: map[string]string{
			systemconfig.FlowMaxActiveKey: "1", systemconfig.FlowDefaultDueHoursKey: "1", systemconfig.FlowReminderMinutesKey: "5", systemconfig.FlowHistoryDaysKey: "180",
		}}); e != nil {
			return e
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.reviewer}).Data(do.AdminUser{Status: 2}).Update(); e != nil {
			return e
		}
		instance, e := startFixture(ctx, id)
		if e != nil {
			return e
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "blocked" {
			return errors.New("missing assignee must block")
		}
		if _, e = startFixture(ctx, id); e == nil {
			return errors.New("active instance limit ignored")
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.reviewer}).Data(do.AdminUser{Status: 1}).Update(); e != nil {
			return e
		}
		if e = New().Act(ctx, fm.ActionInput{ID: instance, Revision: d.Instance.Revision, Action: "retry", RequestKey: fmt.Sprintf("retry_%d", instance)}); e != nil {
			return e
		}
		d, e = New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if e = New().Act(ctx, fm.ActionInput{ID: instance, Revision: d.Instance.Revision, TaskID: d.Tasks[0].ID, Action: "approve", RequestKey: fmt.Sprintf("steal_%d", instance)}); e == nil {
			return errors.New("administrator approved another user's task")
		}
		if _, e = dao.FlowDefinitionRole.Ctx(ctx).TX(tx).Where(do.FlowDefinitionRole{TenantId: "default", DefinitionId: id}).Delete(); e != nil {
			return e
		}
		if _, e = startFixture(ctx, id); e == nil {
			return errors.New("launch grant revocation ignored")
		}
		// Reference checker is read-only and the expiration predicate uses exact times.
		if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: instance, Status: "pending"}).Data(do.FlowTask{DueAt: gtime.New(time.Now().Add(-time.Hour))}).Update(); e != nil {
			return e
		}
		return nil
	})
}

func setupFixtureTx(ctx context.Context, tx gdb.TX) (fixture, error) {
	f := fixture{actor: snowflake.GenID(), reviewer: snowflake.GenID(), second: snowflake.GenID(), outsider: snowflake.GenID()}
	r, e := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Code: "superadmin"}).Fields("id").Value()
	if e != nil {
		return f, e
	}
	f.role = r.Int64()
	if f.role == 0 {
		return f, errors.New("fixture requires superadmin role")
	}
	for _, id := range []int64{f.actor, f.reviewer, f.second, f.outsider} {
		if _, e := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: "default", Username: fmt.Sprintf("flow_fixture_%d", id), Password: "unusable-test-hash", RealName: "流程回归", Status: 1}).Insert(); e != nil {
			return f, e
		}
		if id != f.outsider {
			if _, e := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: id, RoleId: f.role}).Insert(); e != nil {
				return f, e
			}
		}
	}
	return f, nil
}

func TestFlowTimeoutRetentionAndRLSPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		instance, e := startFixture(ctx, id)
		if e != nil {
			return e
		}
		if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: instance, Status: "pending"}).Data(do.FlowTask{DueAt: gtime.New(time.Now().Add(-time.Hour))}).Update(); e != nil {
			return e
		}
		if e = maintenanceTx(ctx, tx); e != nil {
			return e
		}
		if e = maintenanceTx(ctx, tx); e != nil {
			return e
		}
		count, e := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: "default", Title: "flow.inbox_remind_title"}).WhereLike("source_key", fmt.Sprintf("flow:%d:%%", instance)).Count()
		if e != nil {
			return e
		}
		if count != 2 {
			return fmt.Errorf("reminders should dedupe, got %d", count)
		}
		if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
			return e
		}
		if _, e = dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: "default", Id: instance}).Data(do.FlowInstance{EndedAt: gtime.New(time.Now().AddDate(0, 0, -3660))}).Update(); e != nil {
			return e
		}
		if e = maintenanceTx(ctx, tx); e != nil {
			return e
		}
		left, e := dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: instance}).Count()
		if e != nil || left != 0 {
			return fmt.Errorf("retention did not remove child tasks: %d %v", left, e)
		}
		// 按业务代码的方式切到另一个租户（租户号和指向它分区的 search_path 一起换）：不写 schema 的表名落到那个租户的分区，
		// 看不到平台租户的流程定义；经 shared 父表查也看不到（父表启用并强制行级安全）。分区本身不启用行级安全。
		if e = pgtest.CreateTenantTx(ctx, tx, "unrelated_flow_tenant"); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "SET LOCAL ROLE vogo_app"); e != nil {
			return e
		}
		if e = tenancy.SetTenantScopeTx(ctx, tx, "unrelated_flow_tenant"); e != nil {
			return e
		}
		row, e := dao.FlowDefinition.Ctx(ctx).TX(tx).Where("id", id).Fields("id").One()
		if e != nil {
			return e
		}
		if !row.IsEmpty() {
			return errors.New("another tenant's definition is visible through the tenant's own partition")
		}
		viaParent, e := tx.GetValue("SELECT count(*) FROM shared.flow_definition WHERE tenant_id = 'default' AND id = $1", id)
		if e != nil {
			return e
		}
		if viaParent.Int() != 0 {
			return errors.New("RLS on the shared parent exposed another tenant definition")
		}
		if _, e = tx.ExecContext(ctx, "SAVEPOINT denied_write"); e != nil {
			return e
		}
		_, blocked := dao.FlowEvent.Ctx(ctx).TX(tx).Data(do.FlowEvent{Id: snowflake.GenID(), TenantId: "default", InstanceId: instance, Action: "forbidden", RequestKey: "forbidden_write"}).Insert()
		if _, e = tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT denied_write"); e != nil {
			return e
		}
		if blocked == nil {
			return errors.New("RLS allowed cross-tenant write")
		}
		if _, e = tx.ExecContext(ctx, "RESET ROLE"); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "SELECT set_config('app.tenant_id','default',true)"); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, "SET LOCAL enable_seqscan=off"); e != nil {
			return e
		}
		plan, e := tx.GetAll("EXPLAIN SELECT id FROM flow_task WHERE tenant_id=? AND assignee_id=? AND kind='approval' AND status='pending' ORDER BY id DESC LIMIT 20", "default", f.reviewer)
		if e != nil {
			return e
		}
		found := false
		for _, r := range plan {
			if strings.Contains(r["QUERY PLAN"].String(), "flow_task_inbox_idx") {
				found = true
			}
		}
		if !found {
			return errors.New("inbox index was not eligible")
		}
		return nil
	})
}

func TestFlowConcurrentStartAndVotesPostgres(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL")
	}
	var f fixture
	var definition int64
	root := context.Background()
	e := g.DB().Transaction(root, func(ctx context.Context, tx gdb.TX) error {
		if _, e := tx.ExecContext(ctx, "SELECT set_config('app.tenant_id','default',true)"); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, "SET LOCAL search_path TO shared,public"); e != nil {
			return e
		}
		var e error
		f, e = setupFixtureTx(ctx, tx)
		if e != nil {
			return e
		}
		definition, e = makeDefinition(bizctx.WithValues(ctx, bizctx.Values{TenantID: "default", UserID: f.actor}), f, "all")
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	ctx := bizctx.WithValues(root, bizctx.Values{TenantID: "default", UserID: f.actor})
	t.Cleanup(func() {
		e := transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			ids, e := dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: "default", DefinitionId: definition}).Fields("id").Array()
			if e != nil {
				return e
			}
			if len(ids) > 0 {
				if _, e = dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default"}).WhereIn("instance_id", ids).Delete(); e != nil {
					return e
				}
				if _, e = dao.FlowEvent.Ctx(ctx).TX(tx).Where(do.FlowEvent{TenantId: "default"}).WhereIn("instance_id", ids).Delete(); e != nil {
					return e
				}
			}
			people := []int64{f.actor, f.reviewer, f.second, f.outsider}
			notices, e := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: "default"}).WhereIn("user_id", people).Fields("notice_id").Array()
			if e != nil {
				return e
			}
			if _, e = dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{TenantId: "default"}).WhereIn("user_id", people).Delete(); e != nil {
				return e
			}
			if len(notices) > 0 {
				if _, e = dao.AdminNotice.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminNotice{TenantId: "default"}).WhereIn("id", notices).Delete(); e != nil {
					return e
				}
			}
			if _, e = dao.FlowInstance.Ctx(ctx).TX(tx).Where(do.FlowInstance{TenantId: "default", DefinitionId: definition}).Delete(); e != nil {
				return e
			}
			if _, e = dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: "default", DefinitionId: definition}).Delete(); e != nil {
				return e
			}
			if _, e = dao.FlowDefinitionRole.Ctx(ctx).TX(tx).Where(do.FlowDefinitionRole{TenantId: "default", DefinitionId: definition}).Delete(); e != nil {
				return e
			}
			if _, e = dao.FlowDefinition.Ctx(ctx).TX(tx).Where(do.FlowDefinition{TenantId: "default", Id: definition}).Delete(); e != nil {
				return e
			}
			if _, e = dao.AdminUserRole.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUserRole{TenantId: "default"}).WhereIn("user_id", people).Delete(); e != nil {
				return e
			}
			_, e = dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: "default"}).WhereIn("id", people).Delete()
			return e
		})
		if e != nil {
			t.Errorf("fixture cleanup: %v", e)
		}
	})
	input := fm.StartInput{DefinitionID: definition, Title: "并发申请", Priority: "normal", RequestKey: fmt.Sprintf("concurrent_%d", definition), FormData: map[string]any{"amount": 100}}
	type result struct {
		id  int64
		err error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() { id, e := New().StartInstance(ctx, input); results <- result{id, e} }()
	}
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.id != b.id {
		t.Fatalf("concurrent start failed: %v %v", a.err, b.err)
	}
	detail, e := New().Detail(ctx, a.id)
	if e != nil {
		t.Fatal(e)
	}
	votes := make(chan error, 2)
	for _, task := range detail.Tasks {
		go func(task fm.Task) {
			votes <- New().Act(bizctx.WithValues(root, bizctx.Values{TenantID: "default", UserID: task.AssigneeID}), fm.ActionInput{ID: a.id, TaskID: task.ID, Revision: detail.Instance.Revision, Action: "approve", RequestKey: fmt.Sprintf("vote_%d", task.ID)})
		}(task)
	}
	first, second := <-votes, <-votes
	if (first == nil) == (second == nil) {
		t.Fatalf("expected one vote and one revision conflict: %v %v", first, second)
	}
	detail, e = New().Detail(ctx, a.id)
	if e != nil {
		t.Fatal(e)
	}
	for _, task := range detail.Tasks {
		if task.Status == "pending" {
			if _, e = actAs(ctx, a.id, task.AssigneeID, "approve"); e != nil {
				t.Fatal(e)
			}
		}
	}
	detail, e = New().Detail(ctx, a.id)
	if e != nil || detail.Instance.Status != "approved" {
		t.Fatal("retry did not finish exactly once")
	}
}

func TestFlowManagementScopeAndHistoryPaginationPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		dept, otherDept, role := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{dept, otherDept} {
			if _, e := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: "default", Name: fmt.Sprint("flow dept ", id), Pid: 0, TreePath: "0/", Status: 1}).Insert(); e != nil {
				return e
			}
		}
		if _, e := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default"}).WhereIn("id", []int64{f.actor, f.outsider}).Data(do.AdminUser{DeptId: dept}).Update(); e != nil {
			return e
		}
		if _, e := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: "default", Name: "流程范围回归", Code: fmt.Sprint("flow_scope_", role), DataScope: 2, Status: 1}).Insert(); e != nil {
			return e
		}
		if _, e := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: f.outsider, RoleId: role}).Insert(); e != nil {
			return e
		}
		menus, e := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: "default", Type: 3}).WhereIn("auth_code", []string{"flow:instance:manage", "flow:task:handle"}).Fields("id").Array()
		if e != nil {
			return e
		}
		if len(menus) != 2 {
			return errors.New("missing flow permission menu")
		}
		for _, menu := range menus {
			if _, e = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: "default", RoleId: role, MenuId: menu.Int64()}).Insert(); e != nil {
				return e
			}
		}
		definition, e := makeDefinition(ctx, f, "all")
		if e != nil {
			return e
		}
		id, e := startFixture(ctx, definition)
		if e != nil {
			return e
		}
		viewer := bizctx.WithValues(ctx, bizctx.Values{UserID: f.outsider})
		detail, e := New().Detail(viewer, id)
		if e != nil {
			return e
		}
		if !detail.CanManage {
			return errors.New("department manager denied")
		}
		if e = New().Act(viewer, fm.ActionInput{ID: id, TaskID: detail.Tasks[0].ID, Action: "approve", Revision: detail.Instance.Revision, RequestKey: fmt.Sprint("impersonate_", id)}); e == nil {
			return errors.New("manager impersonated approver")
		}
		if _, e = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.outsider}).Data(do.AdminUser{DeptId: otherDept}).Update(); e != nil {
			return e
		}
		if _, e = New().Detail(viewer, id); e == nil {
			return errors.New("cross-department detail exposed")
		}
		_, total, _, e := New().Instances(viewer, fm.Query{View: "manage", DefinitionID: definition})
		if e != nil {
			return e
		}
		if total != 0 {
			return errors.New("cross-department instance listed")
		}
		if _, e = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: "default", Id: role}).Data(do.AdminRole{DataScope: 4}).Update(); e != nil {
			return e
		}
		if _, e = dao.AdminRoleDept.Ctx(ctx).TX(tx).Data(do.AdminRoleDept{Id: snowflake.GenID(), TenantId: "default", RoleId: role, DeptId: dept}).Insert(); e != nil {
			return e
		}
		if _, e = New().Detail(viewer, id); e != nil {
			return fmt.Errorf("explicit extra-department grant: %w", e)
		}
		for n := 0; n < 55; n++ {
			if _, e = dao.FlowEvent.Ctx(ctx).TX(tx).Data(do.FlowEvent{Id: snowflake.GenID(), TenantId: "default", InstanceId: id, Action: "remind", RequestKey: fmt.Sprintf("paging_%d", n)}).Insert(); e != nil {
				return e
			}
		}
		first, e := New().Detail(viewer, id)
		if e != nil {
			return e
		}
		second, e := New().Detail(viewer, id, fm.DetailPages{TaskPage: 1, EventPage: 2})
		if e != nil {
			return e
		}
		if len(first.Events) != 10 || len(second.Events) != 10 || first.Events[9].ID == second.Events[0].ID {
			return errors.New("history pagination lost or duplicated records")
		}
		resized, e := New().Detail(viewer, id, fm.DetailPages{TaskPage: 2, TaskPageSize: 1, EventPage: 2, EventPageSize: 50})
		if e != nil {
			return e
		}
		if len(first.Tasks) != 2 || len(resized.Tasks) != 1 || resized.Tasks[0].ID != first.Tasks[1].ID ||
			len(resized.Events) != first.EventTotal-50 || resized.EventTotal != first.EventTotal || resized.TaskTotal != first.TaskTotal {
			return errors.New("task and event page sizes did not apply independently")
		}
		for _, invalidSize := range []fm.DetailPages{{TaskPageSize: 101}, {EventPageSize: 101}, {TaskPageSize: -1}, {EventPageSize: -1}} {
			if _, e = New().Detail(viewer, id, invalidSize); e == nil {
				return fmt.Errorf("invalid history size accepted: %+v", invalidSize)
			}
		}
		reviewer, e := New().Detail(bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer}), id, fm.DetailPages{TaskPage: 100, EventPage: 1})
		if e != nil {
			return e
		}
		if len(reviewer.Tasks) != 0 || len(reviewer.PendingTasks) != 1 {
			return errors.New("history paging hid actionable task")
		}
		return nil
	})
}

func TestFlowTransferRejectWithdrawAndRevisionPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := makeDefinition(ctx, f, "all")
		if e != nil {
			return e
		}
		if e = New().Publish(ctx, definition, 1); e == nil {
			return errors.New("stale publish revision accepted")
		}
		id, e := startFixture(ctx, definition)
		if e != nil {
			return e
		}
		reviewer := bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer})
		detail, e := New().Detail(reviewer, id)
		if e != nil {
			return e
		}
		task := detail.PendingTasks[0]
		// 接收人没有办理权限时不能转交：任务到了他手里也办不了。
		noHandler := fm.ActionInput{ID: id, TaskID: task.ID, Revision: detail.Instance.Revision, Action: "transfer", Comment: "转交测试", TargetUserID: f.outsider, RequestKey: fmt.Sprint("transfer_denied_", id)}
		// 测试里所有操作并在同一个事务里，被拒的转交写到一半的内容要用保存点退掉（实际请求有自己的事务，整体回滚）。
		if e = tx.SavePoint("transfer_denied"); e != nil {
			return e
		}
		if message, _ := inputerror.Message(New().Act(reviewer, noHandler)); message.Key != "flow.target_cannot_handle" {
			return fmt.Errorf("transferring to a user without flow:task:handle must be refused, got %q", message.Key)
		}
		if e = tx.RollbackTo("transfer_denied"); e != nil {
			return e
		}
		// 转交目标不能是发起人；给夹具外的用户授予办理权限后转交给他。
		if _, e = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: f.outsider, RoleId: f.role}).Insert(); e != nil {
			return e
		}
		req := fm.ActionInput{ID: id, TaskID: task.ID, Revision: detail.Instance.Revision, Action: "transfer", Comment: "转交测试", TargetUserID: f.outsider, RequestKey: fmt.Sprint("transfer_", id)}
		if e = New().Act(reviewer, req); e != nil {
			return e
		}
		if _, e = actAs(ctx, id, f.reviewer, "approve"); e == nil {
			return errors.New("previous assignee approved after transfer")
		}
		if _, e = actAs(ctx, id, f.outsider, "reject"); e != nil {
			return e
		}
		detail, e = New().Detail(ctx, id)
		if e != nil {
			return e
		}
		if detail.Instance.Status != "rejected" {
			return errors.New("rejection not terminal")
		}
		id, e = startFixture(ctx, definition)
		if e != nil {
			return e
		}
		if _, e = actAs(ctx, id, f.actor, "cancel"); e != nil {
			return e
		}
		detail, e = New().Detail(ctx, id)
		if e != nil {
			return e
		}
		if detail.Instance.Status != "cancelled" {
			return errors.New("withdrawal not terminal")
		}
		for _, task := range detail.Tasks {
			if task.Status == "pending" {
				return errors.New("withdrawal left approval pending")
			}
		}
		return nil
	})
}

func TestFlowVersionRetentionPreservesRunningSnapshotPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		instance, e := startFixture(ctx, definition)
		if e != nil {
			return e
		}
		source, e := dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: "default", DefinitionId: definition, Version: 1}).Fields("config").Value()
		if e != nil {
			return e
		}
		rows := []do.FlowVersion{}
		for v := 2; v <= 101; v++ {
			rows = append(rows, do.FlowVersion{Id: snowflake.GenID(), TenantId: "default", DefinitionId: definition, Version: v, Name: "保留期测试", Config: gjson.New(source.Interface()), CreatedBy: f.actor})
		}
		if _, e = dao.FlowVersion.Ctx(ctx).TX(tx).Data(rows).Insert(); e != nil {
			return e
		}
		if e = New().Publish(ctx, definition, 2); e != nil {
			return e
		}
		count, e := dao.FlowVersion.Ctx(ctx).TX(tx).Where(do.FlowVersion{TenantId: "default", DefinitionId: definition}).Count()
		if e != nil {
			return e
		}
		if count != 100 {
			return fmt.Errorf("version retention count %d", count)
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Version != 1 || len(d.Config.Fields) != 1 {
			return errors.New("version cleanup changed running snapshot")
		}
		if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
			return e
		}
		d, e = New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		if d.Instance.Status != "approved" {
			return errors.New("historical flow cannot finish after version cleanup")
		}
		return nil
	})
}

// 非 resubmit 的办理动作不读取表单，但请求体里的 formData 也必须受字节上限约束，不能把超大表单带进事务。
func TestFlowActionRejectsOversizedFormDataPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		instance, e := startFixture(ctx, id)
		if e != nil {
			return e
		}
		reviewer := bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer})
		d, e := New().Detail(reviewer, instance)
		if e != nil {
			return e
		}
		in := fm.ActionInput{ID: instance, Revision: d.Instance.Revision, Action: "approve", RequestKey: fmt.Sprintf("oversized_%d", instance),
			FormData: map[string]any{"amount": strings.Repeat("9", maxFormDataBytes)}}
		for _, task := range d.Tasks {
			if task.AssigneeID == f.reviewer && task.Status == "pending" {
				in.TaskID = task.ID
			}
		}
		if e = New().Act(reviewer, in); e == nil || !strings.Contains(e.Error(), "表单内容过长") {
			return fmt.Errorf("oversized form data on approve: %v", e)
		}
		return nil
	})
}

// 修改已有的委托（保持启用）按版本号更新：换了受托人和时间段后，委托版本加 1，新派的待办交给新的受托人；拿旧版本号
// 再保存报 flow.changed，不覆盖别人刚改过的委托。防的是修改委托不生效，或两个页面同时修改时后到的悄悄覆盖先到的。
func TestFlowDelegationEditUsesTheRevisionPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		id, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		dc := bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer})
		window := func(hours int) (string, string) {
			return time.Now().Add(-time.Hour).Format(time.RFC3339), time.Now().Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
		}
		starts, ends := window(1)
		if e = New().UpdateDelegation(dc, fm.Delegation{DelegateID: f.second, StartsAt: starts, EndsAt: ends, Enabled: true}); e != nil {
			return e
		}
		starts, ends = window(48)
		// 被委托人没有办理权限时不能委托；授予权限后再改成委托给他。
		denied := New().UpdateDelegation(dc, fm.Delegation{DelegateID: f.outsider, StartsAt: starts, EndsAt: ends, Enabled: true, Revision: 1})
		if message, _ := inputerror.Message(denied); message.Key != "flow.target_cannot_handle" {
			return fmt.Errorf("delegating to a user without flow:task:handle must be refused, got %v", denied)
		}
		if _, e = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: "default", UserId: f.outsider, RoleId: f.role}).Insert(); e != nil {
			return e
		}
		if e = New().UpdateDelegation(dc, fm.Delegation{DelegateID: f.outsider, StartsAt: starts, EndsAt: ends, Enabled: true, Revision: 1}); e != nil {
			return fmt.Errorf("editing the delegation: %w", e)
		}
		current, e := New().Delegation(dc)
		if e != nil {
			return e
		}
		if current.Revision != 2 || current.DelegateID != f.outsider || !current.Enabled {
			return fmt.Errorf("the edited delegation = %+v, want revision 2 delegating to %d", current, f.outsider)
		}
		stale := New().UpdateDelegation(dc, fm.Delegation{DelegateID: f.second, StartsAt: starts, EndsAt: ends, Enabled: true, Revision: 1})
		if message, ok := inputerror.Message(stale); !ok || message.Key != "flow.changed" {
			return fmt.Errorf("saving with a stale revision must report flow.changed, got %v", stale)
		}
		instance, e := startFixture(ctx, id)
		if e != nil {
			return e
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		delegated := false
		for _, task := range d.Tasks {
			if task.OriginalUserID == f.reviewer {
				delegated = task.AssigneeID == f.outsider
			}
		}
		if !delegated {
			return fmt.Errorf("the reviewer's task did not go to the edited delegate %d: %+v", f.outsider, d.Tasks)
		}
		return nil
	})
}

// 并发的两次提交都通过了先查后写的检查时，后到的一次撞上唯一约束：要提示「编码已存在」「该业务编号已有进行中的流程」，
// 不能把数据库原始报错当成服务器错误抛出去。这里直接撞约束，核对报错能认出约束名（分区上的索引名和父表一致）。
func TestFlowUniqueConflictsBecomeReadableErrorsPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		code := fmt.Sprintf("test.%d", snowflake.GenID())
		create := func() error {
			c := validConfig()
			c.Steps[0].UserIDs = []string{fmt.Sprint(f.reviewer)}
			_, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: code, Name: "重复编码", Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
			return e
		}
		if e := create(); e != nil {
			return e
		}
		// 撞约束后事务就中止了，用保存点退回去，后面的检查接着用这个事务。
		if e := tx.SavePoint("duplicate_code"); e != nil {
			return e
		}
		if message, _ := inputerror.Message(create()); message.Key != "flow.definition_code_exists" {
			return fmt.Errorf("a duplicate definition code must say the code exists, got %q", message.Key)
		}
		if e := tx.RollbackTo("duplicate_code"); e != nil {
			return e
		}

		id, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		instance := func() error {
			return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
				iid := snowflake.GenID()
				_, e := tx.ExecContext(ctx, `INSERT INTO shared.flow_instance (id, tenant_id, definition_id, version_id, version, flow_name, number, title,
					initiator_id, initiator_name, business_key, request_key, request_hash, status, form_data, config_snapshot)
					VALUES ($1, 'default', $2, 1, 1, '并发', $3, '并发发起', 1, '发起人', 'ORDER-1', $3, 'hash', 'running', '{}', '{}')`,
					iid, id, fmt.Sprintf("FLOW-%d", iid))
				return e
			})
		}
		if e := instance(); e != nil {
			return e
		}
		if got := uniqueConstraint(instance()); got != flowInstanceBusinessActiveIndex {
			return fmt.Errorf("a second running instance for the same business key must hit %s, got %q", flowInstanceBusinessActiveIndex, got)
		}
		return nil
	})
}

// 发起人不能审批自己的申请：审批节点按指定用户分到发起人时跳过他，只留其他处理人；只剩发起人时节点阻塞，
// 不会出现发起人在或签模式下自己点同意就通过。
func TestFlowNeverAssignsTheInitiatorToApproveOwnRequestPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		start := func(userIDs ...int64) (fm.Detail, error) {
			c := validConfig()
			c.Steps[0].Mode = "any"
			c.Steps[0].UserIDs = nil
			for _, id := range userIDs {
				c.Steps[0].UserIDs = append(c.Steps[0].UserIDs, fmt.Sprint(id))
			}
			id, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: "自审", Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
			if e != nil {
				return fm.Detail{}, e
			}
			if e = New().Publish(ctx, id, 1); e != nil {
				return fm.Detail{}, e
			}
			instance, e := startFixture(ctx, id)
			if e != nil {
				return fm.Detail{}, e
			}
			return New().Detail(ctx, instance)
		}
		mixed, e := start(f.actor, f.reviewer)
		if e != nil {
			return e
		}
		// Detail 的 PendingTasks 只列查看人自己的待办，这里按全部任务核对处理人。
		var assignees []int64
		for _, task := range mixed.Tasks {
			if task.Kind == "approval" && task.Status == "pending" {
				assignees = append(assignees, task.AssigneeID)
			}
		}
		if len(assignees) != 1 || assignees[0] != f.reviewer {
			return fmt.Errorf("the initiator must be skipped, pending approval assignees = %v", assignees)
		}
		onlyInitiator, e := start(f.actor)
		if e != nil {
			return e
		}
		if onlyInitiator.Instance.Status != "blocked" {
			return fmt.Errorf("a node assigned only to the initiator must block, got status %s", onlyInitiator.Instance.Status)
		}
		return nil
	})
}
