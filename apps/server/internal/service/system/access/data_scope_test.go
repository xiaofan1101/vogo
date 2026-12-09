package access

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/test/sourcecheck"
)

// 附件等业务在自己的短事务里检查上传人的数据范围，检查必须用调用方传入的事务。
func TestCheckCreatorDataScopeAccessTxUsesTheCallerTransaction(t *testing.T) {
	txChecker := sourcecheck.FunctionBody(t, sourcecheck.Read(t, "data_scope.go"), "CheckCreatorDataScopeAccessTx")
	for _, expected := range []string{"CurrentDataScopeTx(ctx, tx)", "tx.Raw("} {
		if !strings.Contains(txChecker, expected) {
			t.Fatalf("attachment creator data-scope check must bind to the explicit transaction, missing %s", expected)
		}
	}
}

func TestBuildDataScopeCondition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		condition, args, nextIdx := buildDataScopeCondition("u", DataScopeContext{
			Scope:       DataScopeDeptAndChildren,
			UserId:      1001,
			DeptId:      20,
			DeptTreeIds: []int64{20, 21, 22},
		}, 3)

		t.Assert(condition, " AND u.dept_id IN ($3,$4,$5)")
		t.Assert(args, []interface{}{int64(20), int64(21), int64(22)})
		t.Assert(nextIdx, 6)

		condition, args, nextIdx = buildDataScopeCondition("l", DataScopeContext{
			Scope:  DataScopeSelf,
			UserId: 1001,
		}, 2)

		t.Assert(condition, " AND l.user_id = $2")
		t.Assert(args, []interface{}{int64(1001)})
		t.Assert(nextIdx, 3)

		condition, args, nextIdx = buildDataScopeConditionWithColumns(DataScopeColumns{
			Alias:        "u",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, DataScopeContext{
			Scope:       DataScopeSelf,
			UserId:      1001,
			DeptTreeIds: []int64{30, 31},
		}, 2)

		t.Assert(condition, " AND (u.id = $2 OR u.dept_id IN ($3,$4))")
		t.Assert(args, []interface{}{int64(1001), int64(30), int64(31)})
		t.Assert(nextIdx, 5)
	})
}

func TestMergeDataScopeDeptIds(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(MergeDataScopeDeptIds([]int64{20, 21}, []int64{21, 30}), []int64{20, 21, 30})
	})
}

func TestBuildCreatorDataScope(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(
			buildCreatorDataScopeJoin("m", "creator"),
			" LEFT JOIN admin_user creator ON creator.id = m.created_by AND creator.tenant_id = m.tenant_id AND creator.deleted_at IS NULL",
		)

		condition, args, nextIdx := buildCreatorDataScopeCondition("creator", DataScopeContext{
			Scope:       DataScopeDeptAndChildren,
			UserId:      1001,
			DeptId:      20,
			DeptTreeIds: []int64{20, 21},
		}, 4)
		t.Assert(condition, " AND creator.dept_id IN ($4,$5)")
		t.Assert(args, []interface{}{int64(20), int64(21)})
		t.Assert(nextIdx, 6)

		condition, args, nextIdx = buildPlatformAwareCreatorDataScopeCondition("r", "creator", DataScopeContext{
			Scope:  DataScopeDept,
			DeptId: 20,
		}, 2)
		t.Assert(condition, " AND ((r.scope = 'platform' AND r.tenant_id = 'default') OR (creator.dept_id IN ($2)))")
		t.Assert(args, []interface{}{int64(20)})
		t.Assert(nextIdx, 3)
	})
}

// 补充部门生效时包含全部下级：权限页把部门标为可选的条件要和保存时一样，部门连同全部下级都在操作人范围内。
func TestExtraDepartmentIsAssignableOnlyWithItsWholeSubtree(t *testing.T) {
	parents := map[int64]int64{1: 0, 2: 1, 3: 2}
	own := DeptTreesInScope(DataScopeContext{Scope: DataScopeDept, DeptId: 1, DeptTreeIds: []int64{1}}, parents)
	if own[1] || own[2] || own[3] {
		t.Fatalf("a department-only operator cannot grant departments with children outside the scope, got %v", own)
	}
	leaf := DeptTreesInScope(DataScopeContext{Scope: DataScopeDept, DeptId: 3, DeptTreeIds: []int64{3}}, parents)
	if !leaf[3] || leaf[2] {
		t.Fatalf("a leaf inside the scope is assignable and its parent is not, got %v", leaf)
	}
	tree := DeptTreesInScope(DataScopeContext{Scope: DataScopeDeptAndChildren, DeptId: 1, DeptTreeIds: []int64{1, 2, 3}}, parents)
	if !tree[1] || !tree[2] || !tree[3] {
		t.Fatalf("departments whose subtree is in scope must be assignable, got %v", tree)
	}
}
