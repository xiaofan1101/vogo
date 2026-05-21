package service

import (
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestBuildDataScopeCondition(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		condition, args, nextIdx := buildDataScopeCondition("u", dataScopeContext{
			Scope:       DataScopeDeptAndChildren,
			UserId:      1001,
			DeptId:      20,
			DeptTreeIds: []int64{20, 21, 22},
		}, 3)

		t.Assert(condition, " AND u.dept_id IN ($3,$4,$5)")
		t.Assert(args, []interface{}{int64(20), int64(21), int64(22)})
		t.Assert(nextIdx, 6)

		condition, args, nextIdx = buildDataScopeCondition("l", dataScopeContext{
			Scope:  DataScopeSelf,
			UserId: 1001,
		}, 2)

		t.Assert(condition, " AND l.user_id = $2")
		t.Assert(args, []interface{}{int64(1001)})
		t.Assert(nextIdx, 3)

		condition, args, nextIdx = buildDataScopeConditionWithColumns(dataScopeColumns{
			Alias:        "u",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScopeContext{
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
		t.Assert(mergeDataScopeDeptIds([]int64{20, 21}, []int64{21, 30}), []int64{20, 21, 30})
	})
}

func TestBuildCreatorDataScope(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(
			buildCreatorDataScopeJoin("m", "creator"),
			" LEFT JOIN admin_user creator ON creator.id = m.created_by AND creator.tenant_id = m.tenant_id AND creator.deleted_at IS NULL",
		)

		condition, args, nextIdx := buildCreatorDataScopeCondition("creator", dataScopeContext{
			Scope:       DataScopeDeptAndChildren,
			UserId:      1001,
			DeptId:      20,
			DeptTreeIds: []int64{20, 21},
		}, 4)
		t.Assert(condition, " AND creator.dept_id IN ($4,$5)")
		t.Assert(args, []interface{}{int64(20), int64(21)})
		t.Assert(nextIdx, 6)

		condition, args, nextIdx = buildPlatformAwareCreatorDataScopeCondition("r", "creator", dataScopeContext{
			Scope:  DataScopeDept,
			DeptId: 20,
		}, 2)
		t.Assert(condition, " AND ((r.scope = 'platform' AND r.tenant_id = 'default') OR (creator.dept_id IN ($2)))")
		t.Assert(args, []interface{}{int64(20)})
		t.Assert(nextIdx, 3)
	})
}
