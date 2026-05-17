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
	})
}
