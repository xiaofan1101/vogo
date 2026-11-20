package system

import "slices"

// DataScopeCoverage 是数据范围在某类记录上实际可见的部分：全部，或「本人的记录」加若干部门的记录。
// 它与 ApplyDataScopeModelCondition 生成的过滤条件一一对应，用来比较两个时刻的可见范围，
// 例如导出文件生成时和下载时。
type DataScopeCoverage struct {
	All     bool    `json:"all,omitempty"`
	Self    bool    `json:"self,omitempty"`
	DeptIds []int64 `json:"deptIds,omitempty"`
}

// DataScopeCoverageFor 按记录表的数据范围列计算可见范围，判断规则与 ApplyDataScopeModelCondition 相同；
// 表没有部门列时部门范围不起作用，没有本人列时「本人」看不到任何记录。
func DataScopeCoverageFor(scope DataScopeContext, columns DataScopeColumns) DataScopeCoverage {
	if scope.Scope == DataScopeAll {
		return DataScopeCoverage{All: true}
	}
	hasSelfColumn := columns.UserIdColumn != "" || columns.UsernameColumn != ""
	deptIds := scope.DeptTreeIds
	if len(deptIds) == 0 && scope.Scope != DataScopeSelf && scope.DeptId > 0 {
		deptIds = []int64{scope.DeptId}
	}
	if len(deptIds) > 0 && columns.DeptIdColumn != "" {
		return DataScopeCoverage{Self: scope.Scope == DataScopeSelf && hasSelfColumn, DeptIds: slices.Compact(slices.Sorted(slices.Values(deptIds)))}
	}
	return DataScopeCoverage{Self: hasSelfColumn}
}

// Covers 判断 c 能否看到 other 范围内的全部记录：全部范围覆盖一切；「本人」只由「本人」覆盖；部门需是超集。
func (c DataScopeCoverage) Covers(other DataScopeCoverage) bool {
	if c.All {
		return true
	}
	if other.All || (other.Self && !c.Self) {
		return false
	}
	for _, deptId := range other.DeptIds {
		if !slices.Contains(c.DeptIds, deptId) {
			return false
		}
	}
	return true
}
