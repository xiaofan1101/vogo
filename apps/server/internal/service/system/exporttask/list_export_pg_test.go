package exporttask

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func exportActor(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, permissions []string) (*model.ExportTaskCreateInput, error) {
	if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, permissions); err != nil {
		return nil, err
	}
	if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
		return nil, err
	}
	version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
	return &model.ExportTaskCreateInput{ActorUserId: f.Actor, ActorSessionVersion: version}, err
}

func TestListExportPreviewUsesSourcePermissionsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		req, err := exportActor(ctx, tx, f, []string{"system:export:create", "tenant:package:list", "tenant:package:export", "tenant:list"})
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id IN (?)", dao.AdminUserRole.Ctx(ctx).TX(tx).Fields("role_id").Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor})).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"tenant:package.code:hidden"})}).Update(); err != nil {
			return err
		}
		req.ExportType = "tenant"
		if n, _, err := New().Preview(ctx, req); err == nil || n != 0 {
			return fmt.Errorf("list permission alone exposed %d tenants", n)
		}
		name := fmt.Sprintf("plan_%d", snowflake.GenID())
		for i, suffix := range []string{"a", "b"} {
			id := name + suffix
			if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: id, Name: id, Code: "secret_" + id, MaxUsers: (i + 1) * 10, Status: 1, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
		}
		req.ExportType = "tenant_package"
		req.Query = map[string]any{"name": name}
		if n, confirm, err := New().Preview(ctx, req); err != nil || n != 2 || confirm {
			return fmt.Errorf("filtered preview %d %v: %v", n, confirm, err)
		}
		req.Query = nil
		if n, _, err := New().Preview(ctx, req); err != nil || n < 2 {
			return fmt.Errorf("full preview %d: %v", n, err)
		}
		req.Query = map[string]any{"code": name}
		if _, _, err := New().Preview(ctx, req); !isFieldDenied(err) {
			return fmt.Errorf("hidden filter accepted: %v", err)
		}
		req.Query = map[string]any{"sortBy": "code", "sortDirection": "asc"}
		if _, _, err := New().Preview(ctx, req); !isFieldDenied(err) {
			return fmt.Errorf("hidden order accepted without filters: %v", err)
		}
		if _, err := New().Create(ctx, req); !isFieldDenied(err) {
			return fmt.Errorf("created a task ordered by a hidden field: %v", err)
		}
		// 对照列表的默认 ID 顺序，验证预检、任务持久化和最终文件都保留同一排序。
		req.Query = map[string]any{"name": name, "sortBy": "maxUsers", "sortDirection": "desc"}
		if n, _, err := New().Preview(ctx, req); err != nil || n != 2 {
			return fmt.Errorf("sorted preview returned %d: %v", n, err)
		}
		taskID, err := New().Create(ctx, req)
		if err != nil {
			return err
		}
		var task entity.SysExportTask
		if err := dao.SysExportTask.Ctx(ctx).TX(tx).Fields("query").Where(do.SysExportTask{TenantId: consts.DefaultTenantId, Id: taskID}).Scan(&task); err != nil {
			return err
		}
		saved, err := decodeExportTaskEnvelope(task.Query)
		if err != nil || saved.SortBy != "maxUsers" || saved.SortDirection != "desc" || len(saved.Filters) != 1 || saved.Filters["name"] != name || len(req.Query) != 3 {
			return fmt.Errorf("order and filters were not preserved independently: %v", err)
		}
		sorted, err := buildExportTaskFile(ctx, req.ExportType, saved)
		if err != nil {
			return err
		}
		defer sorted.Download.Close()
		content, err := io.ReadAll(sorted.Download)
		first, last := strings.Index(string(content), name+"b"), strings.Index(string(content), name+"a")
		if err != nil || sorted.RowCount != 2 || first < 0 || last <= first || strings.Contains(string(content), "secret_") {
			return fmt.Errorf("wrong order or hidden data in sorted export: %v", err)
		}
		req.Query = map[string]any{"name": name + "a"}
		envelope, err := New().prepare(ctx, req)
		if err != nil {
			return err
		}
		file, err := buildExportTaskFile(ctx, req.ExportType, envelope)
		if err != nil {
			return err
		}
		defer file.Download.Close()
		raw, err := io.ReadAll(file.Download)
		if err != nil || file.RowCount != 1 || !strings.Contains(string(raw), name+"a") || strings.Contains(string(raw), "secret_") {
			return fmt.Errorf("wrong rows or hidden field exported: %v", err)
		}
		return nil
	})
}

func TestListExportSourcesReadAuthorizedPagesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		permissions := []string{"system:export:create"}
		seen := map[string]bool{}
		for _, codes := range exportTypePermissions {
			for _, code := range codes {
				if !seen[code] {
					permissions = append(permissions, code)
					seen[code] = true
				}
			}
		}
		req, err := exportActor(ctx, tx, f, permissions)
		if err != nil {
			return err
		}
		for kind := range listSources {
			req.ExportType = kind
			req.Query = nil
			if kind == "dict_data" {
				req.Query = map[string]any{"dictType": "sys_common_status"}
			}
			if _, _, err := New().Preview(ctx, req); err != nil {
				return fmt.Errorf("preview %s: %w", kind, err)
			}
		}
		return nil
	})
}

func TestTenantExportsRequireEveryPermissionPostgres(t *testing.T) {
	for _, kind := range []string{"tenant", "tenant_package"} {
		for _, missing := range append([]string{"system:export:create"}, exportTypePermissions[kind]...) {
			t.Run(kind+"/"+missing, func(t *testing.T) {
				bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
					var granted []string
					for _, code := range append([]string{"system:export:create"}, exportTypePermissions[kind]...) {
						if code != missing {
							granted = append(granted, code)
						}
					}
					req, err := exportActor(ctx, tx, f, granted)
					if err != nil {
						return err
					}
					req.ExportType = kind
					if n, _, err := New().Preview(ctx, req); err == nil || n != 0 {
						return fmt.Errorf("preview exposed %d rows without %s", n, missing)
					}
					if id, err := New().Create(ctx, req); err == nil || id != 0 {
						return fmt.Errorf("task accepted without %s", missing)
					}
					return nil
				})
			})
		}
	}
}

// 任务列表按调度类型筛选后导出：页面提交的筛选键是 triggerType（和列表接口一致），导出要接受它，不能报字段不支持。
func TestJobExportAcceptsTheTriggerTypeFilterPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		req, err := exportActor(ctx, tx, f, append([]string{"system:export:create"}, exportTypePermissions["job"]...))
		if err != nil {
			return err
		}
		req.ExportType, req.Query = "job", map[string]any{"triggerType": "cron"}
		if _, _, err := New().Preview(ctx, req); err != nil {
			return fmt.Errorf("previewing a job export filtered by trigger type: %w", err)
		}
		return nil
	})
}
