package access

import (
	"context"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/tenancy"
	systemcsvio "vogo/internal/service/system/csvio"
)

var ExportFieldColumns = map[string][]string{
	"user":      {"username", "password", "real_name", "email", "phone", "gender", "dept", "post_codes", "role_codes", "valid_from", "valid_until", "status", "remark", "created_at"},
	"member":    {"user_id", "username", "password", "phone", "email", "nickname", "real_name", "birthday", "gender", "level_id", "level_name", "points", "status", "register_at", "register_ip", "remark", "created_at"},
	"oper_log":  {"id", "title", "method", "url", "ip", "user_agent", "status", "duration_ms", "user_id", "username", "created_at"},
	"login_log": {"id", "username", "ip", "location", "browser", "os", "status", "message", "login_time", "alert_reason"},
}

// userExportColumnSources 用户导出按导入模板写部门名称路径和角色、岗位编码，字段权限仍按对应的编号字段判断。
var userExportColumnSources = map[string]string{"dept": "dept_id", "post_codes": "post_ids", "role_codes": "role_ids"}

func FieldColumnRef(resource, column string) string {
	if source, ok := userExportColumnSources[column]; ok && resource == "system:user" {
		column = source
	}
	info, _ := fieldpolicy.ResourceFor(resource)
	for _, field := range info.Fields {
		if field.Column == column {
			return resource + "." + field.Code
		}
	}
	parts := strings.Split(column, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	key := strings.Join(parts, "")
	if resource == "security:oper-log" && key == "durationMs" {
		key = "duration"
	}
	if resource == "security:login-log" && key == "message" {
		key = "msg"
	}
	return resource + "." + key
}
func CheckExportFieldRefs(ctx context.Context, refs []string) error {
	resource := ""
	if slices.Contains(refs, "security:login-log.alertReason") {
		resource = "security:login-log"
	}
	p, err := FieldPolicyForResource(ctx, resource)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		if !p.Visible(ref) {
			return fieldpolicy.Denied()
		}
	}
	return nil
}
func PrepareFieldCSVDownload(ctx context.Context, resource string, build func(*systemcsvio.CsvDownloadWriter) error) (*systemcsvio.CSVDownload, int64, error) {
	policy, err := FieldPolicyForResource(ctx, resource)
	if err != nil {
		return nil, 0, err
	}
	refs := []string{}
	indices := []int{}
	header := true
	file, size, err := systemcsvio.PrepareCSVDownload(ctx, func(writer *systemcsvio.CsvDownloadWriter) error {
		writer.SelectRow = func(row []string) ([]string, error) {
			if header {
				for index, column := range row {
					ref := FieldColumnRef(resource, column)
					if policy.Visible(ref) {
						indices = append(indices, index)
						refs = append(refs, ref)
					}
				}
				header = false
			}
			selected := make([]string, 0, len(indices))
			for _, index := range indices {
				if index >= len(row) {
					return nil, fieldpolicy.Denied()
				}
				selected = append(selected, row[index])
			}
			return selected, nil
		}
		writer.ValidateFields = func() error { return CheckExportFieldRefs(ctx, refs) }
		if err := build(writer); err != nil {
			return err
		}
		return CheckExportFieldRefs(ctx, refs)
	})
	if err == nil {
		file.FieldRefs = refs
	}
	return file, size, err
}

func PrepareExportReadContext(ctx context.Context, resource string, params any) (context.Context, error) {
	policy, err := FieldPolicyForResource(ctx, resource)
	if err != nil {
		return ctx, err
	}
	result := fieldpolicy.With(ctx, policy, resource)
	if err := listfilter.RecheckSort(result); err != nil {
		return result, err
	}
	// 部分列表路由以资源复数结尾。校验该资源所有 GET 查询映射，不能通过导出筛选隐藏字段。
	if filters, ok := params.(map[string]any); ok {
		for key, candidate := range fieldpolicy.Catalog.Routes {
			if candidate.Resource == resource && strings.HasPrefix(key, "GET ") {
				if err := fieldpolicy.ValidateQueries(policy, candidate, filters); err != nil {
					return result, err
				}
			}
		}
		return result, nil
	}
	var route fieldpolicy.Route
	for key, candidate := range fieldpolicy.Catalog.Routes {
		if candidate.Resource == resource && strings.HasPrefix(key, "GET ") && strings.HasSuffix(key, "/list") {
			route = candidate
			break
		}
	}
	values := map[string]any{}
	for key, v := range gconv.Map(params) {
		values[strings.ToLower(key[:1])+key[1:]] = v
	}
	// Struct zero values represent omitted optional filters. HTTP presence checking
	// happens earlier; export DTOs retain the existing sentinel semantics.
	for key, v := range values {
		if gconv.String(v) == "0" || gconv.String(v) == "-1" {
			delete(values, key)
		}
	}
	return result, fieldpolicy.ValidateQueries(policy, route, values)
}

// FieldPolicyForResource 把异常查看权限和字段权限取交集。导出任务的筛选条件也可能包含异常原因。
// 仅在相关资源上附加限制，避免影响其他业务的审计内容和字段判定。
func FieldPolicyForResource(ctx context.Context, resource string) (fieldpolicy.Policy, error) {
	var result fieldpolicy.Policy
	tenant, actor := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rules, err := CurrentFieldPermissionsTx(ctx, tx, tenant, actor)
		if err != nil {
			return err
		}
		result = rules.policy()
		var grant string
		switch resource {
		case "security:login-log", "system:export-task":
			resource, grant = "security:login-log", "security:admin-alert:list"
		case "member:login-log":
			grant = "security:member-alert:list"
		default:
			return nil
		}
		if result["*"] == FieldPermissionEditable || !result.CanView(resource, "alertReason") {
			return nil
		}
		allowed, err := UserHasAnyAccessCodeTx(ctx, tx, tenant, actor, []string{grant})
		if err != nil {
			return err
		}
		if !allowed {
			result[resource+".alertReason"] = FieldPermissionHidden
		}
		return nil
	})
	return result, err
}
