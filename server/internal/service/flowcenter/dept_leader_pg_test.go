package flowcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	systemaccess "vogo/internal/service/system/access"
)

// 处理人选「发起人的部门负责人」：取发起时所在部门的负责人；没设负责人、或负责人就是发起人时往上级找；都没有时转为异常并写明原因，
// 设好负责人后重试就能继续。找到的负责人办不了时停下来等管理员改派，不悄悄换成上级。
func TestFlowDeptLeaderApprovesPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		if e := addRoleTx(ctx, tx, f.role, f.outsider); e != nil {
			return e
		}
		top, e := newDeptTx(ctx, tx, f.second)
		if e != nil {
			return e
		}
		middle, e := newDeptTx(ctx, tx, 0, top)
		if e != nil {
			return e
		}
		own, e := newDeptTx(ctx, tx, f.reviewer, top, middle)
		if e != nil {
			return e
		}
		orphan, e := newDeptTx(ctx, tx, 0)
		if e != nil {
			return e
		}
		step := named("直属负责人审批", approvalBy("leader"))
		step.AssigneeType, step.UserIDs = "deptLeader", nil
		definition, e := publishSteps(ctx, f, nil, []fm.Step{step})
		if e != nil {
			return e
		}
		setLeader := func(dept, leader int64) error {
			return one(dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: "default", Id: dept}).Data(do.AdminDept{LeaderUserId: leader}).Update())
		}
		start := func(dept int64) (int64, fm.Detail, []int64, error) {
			if e := setDeptTx(ctx, tx, f.actor, dept); e != nil {
				return 0, fm.Detail{}, nil, e
			}
			instance, e := startWith(ctx, definition, map[string]any{})
			if e != nil {
				return 0, fm.Detail{}, nil, e
			}
			d, assignees, e := flowStateTx(ctx, tx, instance)
			return instance, d, assignees, e
		}
		expect := func(name string, dept, leader int64) error {
			if _, d, assignees, e := start(dept); e != nil || d.Instance.Status != "running" || !slices.Equal(assignees, []int64{leader}) {
				return fmt.Errorf("%s: status %s assignees %v %v, want %d", name, d.Instance.Status, assignees, e, leader)
			}
			return nil
		}
		if e = expect("own department has a leader", own, f.reviewer); e != nil {
			return e
		}
		if e = expect("no leader, go up", middle, f.second); e != nil {
			return e
		}
		if e = setLeader(own, f.actor); e != nil {
			return e
		}
		if e = expect("the initiator leads the department", own, f.second); e != nil {
			return e
		}

		for _, c := range []struct {
			dept int64
			name string
		}{{orphan, "no leader anywhere"}, {0, "no department"}} {
			instance, d, _, e := start(c.dept)
			if e != nil {
				return e
			}
			if d.Instance.Status != "blocked" || d.BlockedReason != "「直属负责人审批」找不到部门负责人：发起人所在部门和上级部门都没有设置负责人" {
				return fmt.Errorf("%s: status %s reason %q", c.name, d.Instance.Status, d.BlockedReason)
			}
			if c.dept == 0 {
				continue
			}
			if e = setLeader(orphan, f.outsider); e != nil {
				return e
			}
			if e = New().Act(asUser(ctx, f.second), actionOn(d, "retry")); e != nil {
				return e
			}
			if d, assignees, e := flowStateTx(ctx, tx, instance); e != nil || d.Instance.Status != "running" || !slices.Equal(assignees, []int64{f.outsider}) {
				return fmt.Errorf("retry after setting a leader: status %s assignees %v %v", d.Instance.Status, assignees, e)
			}
		}

		if e = setLeader(own, f.reviewer); e != nil {
			return e
		}
		if e = setUserStatusTx(ctx, tx, f.reviewer, userDisabled); e != nil {
			return e
		}
		instance, d, _, e := start(own)
		if e != nil {
			return e
		}
		if d.Instance.Status != "blocked" || d.BlockedReason != "直属负责人审批没有有效处理人" {
			return fmt.Errorf("the leader left: status %s reason %q", d.Instance.Status, d.BlockedReason)
		}
		if e = New().Act(asUser(ctx, f.second), reassignInput(d, 0, f.outsider)); e != nil {
			return e
		}
		if d, assignees, e := flowStateTx(ctx, tx, instance); e != nil || d.Instance.Status != "running" || !slices.Equal(assignees, []int64{f.outsider}) {
			return fmt.Errorf("reassigned: status %s assignees %v %v", d.Instance.Status, assignees, e)
		}
		return nil
	})
}

// 选人时按用途过滤：办理用的只列能办理的，抄送用的只列能查看流程的；流程谁都能选，部门只给管理员、只列他数据范围内的。
func TestFlowOptionsFollowThePurposePostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		own, e := newDeptTx(ctx, tx, 0)
		if e != nil {
			return e
		}
		if _, e = newDeptTx(ctx, tx, 0); e != nil {
			return e
		}
		viewerRole, e := permissionRoleTx(ctx, tx, systemaccess.DataScopeDept, "flow:task:list")
		if e != nil {
			return e
		}
		managerRole, e := permissionRoleTx(ctx, tx, systemaccess.DataScopeDept, manageCode)
		if e != nil {
			return e
		}
		nobody, e := newUserTx(ctx, tx, own)
		if e != nil {
			return e
		}
		viewer, e := newUserTx(ctx, tx, own, viewerRole)
		if e != nil {
			return e
		}
		manager, e := newUserTx(ctx, tx, own, managerRole)
		if e != nil {
			return e
		}
		definition, e := makeDefinition(ctx, f, "any")
		if e != nil {
			return e
		}
		people := []int64{nobody, viewer, manager, f.reviewer}
		listed := func(ctx context.Context, in fm.OptionQuery, only []int64) ([]int64, error) {
			items, e := New().Options(ctx, in)
			ids := []int64{}
			for _, item := range items {
				if only == nil || slices.Contains(only, item.ID) {
					ids = append(ids, item.ID)
				}
			}
			slices.Sort(ids)
			return ids, e
		}
		for purpose, want := range map[string][]int64{"": people, "handle": {f.reviewer}, "view": {viewer, manager, f.reviewer}} {
			want = slices.Sorted(slices.Values(want))
			got := []int64{}
			for _, keyword := range []string{"flow_member_", "flow_fixture_"} {
				ids, e := listed(ctx, fm.OptionQuery{Kind: "users", Purpose: purpose, Keyword: keyword}, people)
				if e != nil {
					return e
				}
				got = append(got, ids...)
			}
			if slices.Sort(got); !slices.Equal(got, want) {
				return fmt.Errorf("users for %q = %v, want %v", purpose, got, want)
			}
		}
		if got, e := listed(asUser(ctx, viewer), fm.OptionQuery{Kind: "definitions"}, []int64{definition}); e != nil || len(got) != 1 {
			return fmt.Errorf("definitions for a viewer = %v %v", got, e)
		}
		if got, e := listed(asUser(ctx, manager), fm.OptionQuery{Kind: "depts"}, nil); e != nil || !slices.Equal(got, []int64{own}) {
			return fmt.Errorf("departments for a manager = %v %v, want only %d", got, e, own)
		}
		if got, e := refusedKey(tx, func() error { _, e := New().Options(asUser(ctx, viewer), fm.OptionQuery{Kind: "depts"}); return e }); e != nil || got != "flow.not_found_or_forbidden" {
			return fmt.Errorf("departments for a viewer: %q %v", got, e)
		}

		// 抄送给看不了流程的人：发布时拦下。
		cc := ccTo(nobody)
		id, e := New().CreateDefinition(ctx, fm.DefinitionCreateInput{Code: fmt.Sprintf("test.%d", nobody), Name: "抄送", Config: fm.Config{Steps: []fm.Step{cc, approvalBy("review", f.reviewer)}}})
		if e != nil {
			return e
		}
		if got, e := refusedKey(tx, func() error { return New().Publish(ctx, id, 1) }); e != nil || got != "flow.cc_cannot_view" {
			return fmt.Errorf("publishing a cc to someone who cannot view: %q %v", got, e)
		}
		return nil
	})
}
