package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	"vogo/utility/snowflake"
)

// progressOf 把进度写成「状态 处理人数」，便于整段比较。
func progressOf(ctx context.Context, instance int64) ([]string, error) {
	d, e := New().Detail(ctx, instance)
	got := []string{}
	for _, step := range d.Progress {
		got = append(got, fmt.Sprintf("%s %d", step.Status, step.PeopleTotal))
	}
	return got, e
}

// 详情进度写明每个节点的真实状态：没命中条件的是「跳过」，不能显示成已完成；退回再提交后还没走到的不带上一轮的人。
// 列表写明停在哪个节点、等谁：进行中是未办的审批人（最多列 3 个），已退回是发起人，已结束为空。
func TestFlowProgressShowsWhereItIsPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		if e := addRoleTx(ctx, tx, f.role, f.outsider); e != nil {
			return e
		}
		extra := named("大额审批", approvalBy("extra", f.second))
		extra.Condition = &fm.Condition{Field: "amount", Operator: "gt", Value: "100"}
		last := named("会签", approvalBy("last", f.reviewer, f.second, f.outsider))
		last.Mode = "all"
		definition, e := publishSteps(ctx, f, []fm.Field{{Key: "amount", Label: "金额", Type: "integer"}},
			[]fm.Step{named("初审", approvalBy("first", f.reviewer)), extra, ccTo(f.outsider), last})
		if e != nil {
			return e
		}
		instance, e := startWith(ctx, definition, map[string]any{"amount": 1})
		if e != nil {
			return e
		}
		expect := func(step string, progress []string, current string, handlers int, total int) error {
			got, e := progressOf(ctx, instance)
			if e != nil || !slices.Equal(got, progress) {
				return fmt.Errorf("%s: progress = %v %v, want %v", step, got, e, progress)
			}
			items, _, _, e := New().Instances(ctx, fm.Query{View: "mine"})
			if e != nil || len(items) != 1 {
				return fmt.Errorf("%s: %d items %v", step, len(items), e)
			}
			if x := items[0]; x.CurrentStep != current || len(x.CurrentHandlers) != handlers || x.CurrentHandlerTotal != total {
				return fmt.Errorf("%s: at %q waiting for %v (%d), want %q %d (%d)", step, x.CurrentStep, x.CurrentHandlers, x.CurrentHandlerTotal, current, handlers, total)
			}
			return nil
		}
		if e = expect("started", []string{"current 1", "skipped 0", "waiting 0", "waiting 0"}, "初审", 1, 1); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.reviewer, "approve"); e != nil {
			return e
		}
		if e = expect("at the last step", []string{"done 1", "skipped 0", "done 1", "current 3"}, "会签", 3, 3); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.second, "return"); e != nil {
			return e
		}
		if e = expect("returned", []string{"done 1", "skipped 0", "done 1", "returned 3"}, "会签", 1, 1); e != nil {
			return e
		}
		d, e := New().Detail(ctx, instance)
		if e != nil {
			return e
		}
		resubmit := actionOn(d, "resubmit")
		resubmit.FormData = map[string]any{"amount": 200}
		if e = New().Act(ctx, resubmit); e != nil {
			return e
		}
		if e = expect("resubmitted with a larger amount", []string{"current 1", "waiting 0", "waiting 0", "waiting 0"}, "初审", 1, 1); e != nil {
			return e
		}
		if _, e = actAs(ctx, instance, f.actor, "cancel"); e != nil {
			return e
		}
		return expect("withdrawn", []string{"stopped 1", "waiting 0", "waiting 0", "waiting 0"}, "", 0, 0)
	})
}

// 待办先列特急、紧急，同级里截止时间早的在前；截止时间是本人那条待办的。带关键字搜索时一样。
func TestFlowTodoListsUrgentFirstPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		both := approvalBy("review", f.reviewer, f.second)
		both.Mode = "all"
		definition, e := publishSteps(ctx, f, nil, []fm.Step{both})
		if e != nil {
			return e
		}
		now := time.Now()
		want := []string{"特急", "紧急但很晚", "普通快到期", "普通晚到期"}
		for _, c := range []struct {
			title, priority string
			due             time.Duration
		}{{"普通晚到期", "normal", 9 * time.Hour}, {"特急", "critical", 8 * time.Hour}, {"普通快到期", "normal", time.Hour}, {"紧急但很晚", "urgent", 90 * time.Hour}} {
			instance, e := New().StartInstance(ctx, fm.StartInput{DefinitionID: definition, Title: c.title, RequestKey: fmt.Sprintf("request_%d", snowflake.GenID()), Priority: c.priority, FormData: map[string]any{}})
			if e != nil {
				return e
			}
			for user, due := range map[int64]time.Duration{f.reviewer: c.due, f.second: time.Minute} {
				if e = one(dao.FlowTask.Ctx(ctx).TX(tx).Where(do.FlowTask{TenantId: "default", InstanceId: instance, AssigneeId: user}).Data(do.FlowTask{DueAt: gtime.New(now.Add(due))}).Update()); e != nil {
					return e
				}
			}
		}
		for _, keyword := range []string{"", "FLOW"} {
			items, _, _, e := New().Instances(asUser(ctx, f.reviewer), fm.Query{View: "todo", Keyword: keyword})
			if e != nil {
				return e
			}
			got := []string{}
			for _, item := range items {
				got = append(got, item.Title)
			}
			if !slices.Equal(got, want) {
				return fmt.Errorf("todo with keyword %q = %v, want %v", keyword, got, want)
			}
			if left := gtime.New(items[0].DueAt).Sub(gtime.New(now)); left < 7*time.Hour {
				return fmt.Errorf("due in %s, want this reviewer's own task (8h)", left)
			}
		}
		return nil
	})
}

// 发布后又改了草稿、名称或分类才算「有未发布的修改」；只改说明、启用状态和发起角色立即生效，不算；没发布过的也不算。
func TestFlowDefinitionTellsUnpublishedChangesPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		c := fm.Config{Fields: []fm.Field{{Key: "kind", Label: "类型", Type: "select", Options: []string{"甲", "乙"}}}, Steps: []fm.Step{approvalBy("review", f.reviewer)}}
		name := fmt.Sprintf("草稿提示%d", snowflake.GenID())
		id, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", snowflake.GenID()), Name: name, Enabled: true, Config: c, RoleIDs: []string{fmt.Sprint(f.role)}})
		if e != nil {
			return e
		}
		expect := func(step string, want bool) error {
			items, _, e := New().Definitions(ctx, fm.Query{Keyword: name})
			if e != nil || len(items) != 1 {
				return fmt.Errorf("%s: %d definitions %v", step, len(items), e)
			}
			d, _, e := New().Definition(ctx, id, false)
			if e != nil || items[0].UnpublishedChanges != want || d.UnpublishedChanges != want {
				return fmt.Errorf("%s: unpublished changes list=%v detail=%v %v, want %v", step, items[0].UnpublishedChanges, d.UnpublishedChanges, e, want)
			}
			return nil
		}
		publish := func() error {
			d, _, e := New().Definition(ctx, id, false)
			if e != nil {
				return e
			}
			return New().Publish(ctx, id, d.Revision)
		}
		if e = expect("never published", false); e != nil {
			return e
		}
		if e = publish(); e != nil {
			return e
		}
		if e = expect("just published", false); e != nil {
			return e
		}
		for _, change := range []struct {
			name string
			want bool
			edit func(*fm.DefinitionUpdateInput)
		}{
			{"description and switch", false, func(in *fm.DefinitionUpdateInput) { in.Description, in.Enabled, in.RoleIDs = "新说明", false, nil }},
			{"step name", true, func(in *fm.DefinitionUpdateInput) { in.Config.Steps[0].Name = "改了节点名" }},
			{"changed back", false, func(in *fm.DefinitionUpdateInput) { in.Config.Steps[0].Name = "review" }},
			{"category", true, func(in *fm.DefinitionUpdateInput) { in.Category = "新分类" }},
		} {
			if e = editDefinition(ctx, id, change.edit); e != nil {
				return e
			}
			if e = expect(change.name, change.want); e != nil {
				return e
			}
		}
		if e = publish(); e != nil {
			return e
		}
		return expect("published again", false)
	})
}
