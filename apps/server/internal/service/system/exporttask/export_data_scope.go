package exporttask

import (
	"context"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	systemaccess "vogo/internal/service/system/access"
)

// exportDataScopeColumns 与各列表的本人、部门过滤列保持一致。没有按部门或个人筛选的资源仍需校验业务权限和租户范围。
var exportDataScopeColumns = map[string]systemaccess.DataScopeColumns{
	"tenant":           {},
	"tenant_package":   {},
	"order":            {},
	"payment":          {},
	"refund":           {},
	"invoice":          {},
	"contract":         {},
	"balance_log":      {Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"points_log":       {Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"checkin":          {Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"member_login_log": {Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"member_group":     {},
	"member_level":     {},
	"member_notice":    {},
	"sms_log":          {},
	"cron_log":         {},
	"alert_incident":   {},
	"role":             {},
	"post":             {},
	"dict_type":        {},
	"dict_data":        {},
	"article":          {UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"document":         {UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"notice":           {},
	"attachment":       {UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"release":          {},
	"job":              {UserIdColumn: "created_by", DeptIdColumn: "dept_id"},
	"execution":        {UserIdColumn: "created_by", DeptIdColumn: "dept_id"},
	"alert_event":      {UserIdColumn: "created_by", DeptIdColumn: "dept_id"},
	"delivery":         {},
	"employee":         {UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"user":             {Alias: "u", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"member":           {Alias: "creator", UserIdColumn: "id", DeptIdColumn: "dept_id"},
	"oper_log":         {Alias: "l", UserIdColumn: "user_id"},
	"login_log":        {Alias: "l", UserIdColumn: "user_id"},
}

func exportDataScopeChangedError() error {
	return inputerror.New(consts.CodeNoPermission, "export.data_scope_changed")
}

// currentExportDataScope 计算操作人此刻在该导出类型上实际可见的数据范围；加入调用方的租户事务，没有时开启一个。
func currentExportDataScope(ctx context.Context, exportType string) (systemaccess.DataScopeCoverage, error) {
	columns, ok := exportDataScopeColumns[exportType]
	if !ok {
		return systemaccess.DataScopeCoverage{}, exportTaskInputError("export.task_type_invalid")
	}
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return systemaccess.DataScopeCoverage{}, err
	}
	return systemaccess.DataScopeCoverageFor(scope, columns), nil
}

// ensureExportDataScopeCovers 要求操作人当前的数据范围覆盖导出文件生成时记下的范围；没有记录范围的文件一律拒绝。
func ensureExportDataScopeCovers(ctx context.Context, exportType string, built *systemaccess.DataScopeCoverage) error {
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
func ensureExportDataScopeNotWidened(ctx context.Context, exportType string, built systemaccess.DataScopeCoverage) error {
	current, err := currentExportDataScope(ctx, exportType)
	if err != nil {
		return err
	}
	if !built.Covers(current) {
		return exportDataScopeChangedError()
	}
	return nil
}
