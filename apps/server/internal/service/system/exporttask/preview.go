package exporttask

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	memberservice "vogo/internal/service/member"
	systemaccess "vogo/internal/service/system/access"
	systemuser "vogo/internal/service/system/user"
)

const confirmExportRows = 10_000

// 前端的 useListExport 也读取这份清单。每项列出的业务权限必须全部持有。
// 创建任务的通用权限单独校验，下载和重试仍使用各自的操作权限。
//
//go:embed permissions.json
var permissionsJSON []byte

var exportTypePermissions = func() map[string][]string {
	var types map[string][]string
	if err := json.Unmarshal(permissionsJSON, &types); err != nil {
		panic(err)
	}
	return types
}()

func canExportResource(ctx context.Context, actor int64, permissions []string) (bool, error) {
	if len(permissions) == 0 {
		return false, nil
	}
	for _, code := range permissions {
		if code == "" || (strings.HasPrefix(code, "tenant:") && bizctx.TenantID(ctx) != consts.DefaultTenantId) {
			return false, nil
		}
		allowed, err := systemaccess.HasAnyAccessCode(ctx, actor, []string{code})
		if err != nil || !allowed {
			return false, err
		}
	}
	return true, nil
}

func (s *sExportTask) Preview(ctx context.Context, input *model.ExportTaskCreateInput) (int, bool, error) {
	envelope, err := s.prepare(ctx, input)
	if err != nil {
		return 0, false, err
	}
	n, err := countExportRows(ctx, input.ExportType, envelope)
	if err != nil {
		return 0, false, err
	}
	if n > maxExportTaskRows {
		return 0, false, exportTaskInputError("export.too_many_rows")
	}
	return n, n > confirmExportRows, nil
}

func validateExportCount(n int, confirmed bool) error {
	switch {
	case n <= 0:
		return exportTaskInputError("export.empty")
	case n > maxExportTaskRows:
		return exportTaskInputError("export.too_many_rows")
	case n > confirmExportRows && !confirmed:
		return exportTaskInputError("export.confirm_required")
	default:
		return nil
	}
}

func countExportRows(ctx context.Context, kind string, e exportTaskEnvelope) (int, error) {
	ctx = pgmodel.WithListTotalLimit(ctx, maxExportTaskRows)
	ctx, err := e.sortedContext(ctx, kind)
	if err != nil {
		return 0, err
	}
	switch kind {
	case "user":
		r, err := systemuser.User().ExportCSVPage(ctx, userExportInput(e), 1)
		if err != nil {
			return 0, err
		}
		return r.Total, nil
	case "member":
		r, err := memberservice.Member().ExportCSVPage(ctx, memberExportInput(e), 1)
		if err != nil {
			return 0, err
		}
		return r.Total, nil
	case "oper_log":
		r, err := exportOperLogPage(ctx, e, exportSnapshotEnd(time.Now()), operLogInput(e.Filters, 1, 1))
		if err != nil {
			return 0, err
		}
		return r.Total, nil
	case "login_log":
		r, err := exportLoginLogPage(ctx, e, exportSnapshotEnd(time.Now()), loginLogInput(e.Filters, 1, 1))
		if err != nil {
			return 0, err
		}
		return r.Total, nil
	default:
		source, ok := listSources[kind]
		if !ok {
			return 0, exportTaskInputError("export.type_unsupported")
		}
		r, err := source.page(ctx, kind, e, 1, 1)
		return r.total, err
	}
}

func userExportInput(envelope exportTaskEnvelope) model.UserCSVExportInput {
	filters := envelope.Filters
	return model.UserCSVExportInput{Filters: gconv.String(filters["filters"]), ActorUserId: envelope.ActorUserId, ActorSessionVersion: envelope.ActorSessionVersion,
		Phone: gconv.String(filters["phone"]), Email: gconv.String(filters["email"]), RoleId: gconv.Int64(filters["roleId"]), LockedState: gconv.String(filters["lockedState"]), CreatedFrom: gconv.String(filters["createdFrom"]), CreatedTo: gconv.String(filters["createdTo"]),
		Username: gconv.String(filters["username"]), RealName: gconv.String(filters["realName"]),
		DeptId: gconv.Int64(filters["deptId"]), Status: gconv.Int(filters["status"])}
}

func operLogInput(filters map[string]any, page, size int) *model.OperLogListInput {
	return &model.OperLogListInput{Page: page, PageSize: size,
		Target: gconv.String(filters["target"]), Module: gconv.String(filters["module"]), Username: gconv.String(filters["username"]), Status: gconv.Int(filters["status"]),
		BeginTime: gconv.String(filters["beginTime"]), EndTime: gconv.String(filters["endTime"])}
}

func loginLogInput(filters map[string]any, page, size int) *model.LoginLogListInput {
	return &model.LoginLogListInput{Page: page, PageSize: size,
		Username: gconv.String(filters["username"]), Ip: gconv.String(filters["ip"]), Status: gconv.Int(filters["status"]),
		BeginTime: gconv.String(filters["beginTime"]), EndTime: gconv.String(filters["endTime"])}
}
