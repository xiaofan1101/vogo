package exporttask

import (
	"context"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	systemservice "vogo/internal/service/system"
)

// exportDataScopeColumns 是各导出类型在列表查询里套用数据范围的列，与对应列表传给 ApplyDataScopeModelCondition 的一致：
// 用户按账号本人和所属部门，会员按创建人和创建人部门，操作日志按操作人，登录日志按登录账号。
var exportDataScopeColumns = map[string]systemservice.DataScopeColumns{
	"user":      {Alias: "u", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"member":    {Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"oper_log":  {Alias: "l", UserIdColumn: "user_id"},
	"login_log": {Alias: "l", UsernameColumn: "username"},
}

func exportDataScopeChangedError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "数据范围已变化，请重新导出")
}

// currentExportDataScope 计算操作人此刻在该导出类型上实际可见的数据范围；加入调用方的租户事务，没有时开启一个。
func currentExportDataScope(ctx context.Context, exportType string) (systemservice.DataScopeCoverage, error) {
	columns, ok := exportDataScopeColumns[exportType]
	if !ok {
		return systemservice.DataScopeCoverage{}, exportTaskInputError("导出任务类型无效")
	}
	scope, err := systemservice.Role().CurrentDataScope(ctx)
	if err != nil {
		return systemservice.DataScopeCoverage{}, err
	}
	return systemservice.DataScopeCoverageFor(scope, columns), nil
}

// ensureExportDataScopeCovers 要求操作人当前的数据范围覆盖导出文件生成时记下的范围；没有记录范围的文件一律拒绝。
func ensureExportDataScopeCovers(ctx context.Context, exportType string, built *systemservice.DataScopeCoverage) error {
	if built == nil {
		return exportDataScopeChangedError()
	}
	current, err := currentExportDataScope(ctx, exportType)
	if err != nil {
		return err
	}
	if !current.Covers(*built) {
		return exportDataScopeChangedError()
	}
	return nil
}

// ensureExportDataScopeNotWidened 在保存导出结果前确认生成期间数据范围没有扩大：扩大后读到的页可能超出快照，
// 快照就不能代表文件内容，任务失败后重新导出。
func ensureExportDataScopeNotWidened(ctx context.Context, exportType string, built systemservice.DataScopeCoverage) error {
	current, err := currentExportDataScope(ctx, exportType)
	if err != nil {
		return err
	}
	if !built.Covers(current) {
		return exportDataScopeChangedError()
	}
	return nil
}
