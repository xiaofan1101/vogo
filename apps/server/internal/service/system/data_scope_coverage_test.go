package system

import (
	"reflect"
	"testing"
)

var (
	userAndDeptColumns = DataScopeColumns{Alias: "u", UserIdColumn: "id", DeptIdColumn: "dept_id"}
	userOnlyColumns    = DataScopeColumns{Alias: "l", UserIdColumn: "user_id"}
	usernameColumns    = DataScopeColumns{Alias: "l", UsernameColumn: "username"}
)

// 可见范围与 ApplyDataScopeModelCondition 的过滤条件一致：本人列、部门列缺失时对应的范围不起作用。
func TestDataScopeCoverageMatchesTheListFilter(t *testing.T) {
	for _, test := range []struct {
		name    string
		scope   DataScopeContext
		columns DataScopeColumns
		want    DataScopeCoverage
	}{
		{"all", DataScopeContext{Scope: DataScopeAll, DeptId: 3}, userAndDeptColumns, DataScopeCoverage{All: true}},
		{"department falls back to own department", DataScopeContext{Scope: DataScopeDept, DeptId: 3}, userAndDeptColumns, DataScopeCoverage{DeptIds: []int64{3}}},
		{"department tree is sorted and unique", DataScopeContext{Scope: DataScopeDeptAndChildren, DeptId: 3, DeptTreeIds: []int64{5, 3, 5}}, userAndDeptColumns, DataScopeCoverage{DeptIds: []int64{3, 5}}},
		{"self with extra departments", DataScopeContext{Scope: DataScopeSelf, DeptId: 3, DeptTreeIds: []int64{8}}, userAndDeptColumns, DataScopeCoverage{Self: true, DeptIds: []int64{8}}},
		{"self ignores own department", DataScopeContext{Scope: DataScopeSelf, DeptId: 3}, userAndDeptColumns, DataScopeCoverage{Self: true}},
		{"department without a department column is self", DataScopeContext{Scope: DataScopeDept, DeptId: 3}, userOnlyColumns, DataScopeCoverage{Self: true}},
		{"username column counts as self", DataScopeContext{Scope: DataScopeDeptAndChildren, DeptTreeIds: []int64{3}}, usernameColumns, DataScopeCoverage{Self: true}},
		{"department without own department is self", DataScopeContext{Scope: DataScopeDept}, userAndDeptColumns, DataScopeCoverage{Self: true}},
	} {
		if got := DataScopeCoverageFor(test.scope, test.columns); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: got %+v, want %+v", test.name, got, test.want)
		}
	}
}

// 全部范围覆盖一切；「本人」只由「本人」覆盖；部门需是超集；什么都看不到的范围被任何范围覆盖。
func TestDataScopeCoverageCovers(t *testing.T) {
	all := DataScopeCoverage{All: true}
	self := DataScopeCoverage{Self: true}
	dept3 := DataScopeCoverage{DeptIds: []int64{3}}
	dept35 := DataScopeCoverage{DeptIds: []int64{3, 5}}
	selfDept3 := DataScopeCoverage{Self: true, DeptIds: []int64{3}}
	for _, test := range []struct {
		name            string
		current, before DataScopeCoverage
		want            bool
	}{
		{"all covers all", all, all, true},
		{"all covers departments", all, dept35, true},
		{"departments do not cover all", dept35, all, false},
		{"self does not cover all", self, all, false},
		{"superset of departments", dept35, dept3, true},
		{"subset of departments", dept3, dept35, false},
		{"departments do not cover self", dept35, self, false},
		{"self covers self", self, self, true},
		{"self does not cover departments", self, dept3, false},
		{"self with departments covers each part", selfDept3, self, true},
		{"self with departments covers its departments", selfDept3, dept3, true},
		{"nothing visible is always covered", self, DataScopeCoverage{}, true},
	} {
		if got := test.current.Covers(test.before); got != test.want {
			t.Errorf("%s: got %v, want %v", test.name, got, test.want)
		}
	}
}
