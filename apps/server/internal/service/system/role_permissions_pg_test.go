package system

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func TestRoleWorkspaceRejectsRetiredFieldGrantsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		workspace, err := Role().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		input := &model.RoleEditInput{Id: f.Role, Name: workspace.Snapshot.Role.Name, Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: DataScopeSelf, FieldPermissions: []string{"system:dept..leader:hidden"}, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}
		if Role().Edit(ctx, input) == nil {
			return errors.New("retired grant accepted")
		}
		stored, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Fields("field_permissions").Value()
		if err != nil {
			return err
		}
		if !slices.Equal(stored.Strings(), workspace.Snapshot.Role.FieldPermissions) {
			return errors.New("rejected grant changed permissions")
		}
		return nil
	})
}

func TestRoleWorkspaceAtomicSaveAndStaleVersionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		existing, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Code: OpenAPIConfigRead}).Fields("id").Value()
		if err != nil {
			return err
		}
		if _, err := OpenAPIManagement().SaveAPI(ctx, model.OpenAPIRegistrationInput{Id: existing.Int64(), Code: OpenAPIConfigRead, Name: "Workspace test", AuthMode: "token", Status: 1}); err != nil {
			return err
		}
		workspace, err := Role().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		input := &model.RoleEditInput{Id: f.Role, Name: "权限回归", Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: DataScopeSelf, MenuIds: []int64{}, DeptIds: []int64{}, FieldPermissions: []string{"system:user.realName:readonly"}, APIPermissions: []string{OpenAPIConfigRead}, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}
		ctx, _, err = reserveOperationLogForTest(ctx, tx)
		if err != nil {
			return err
		}
		if err := Role().Edit(ctx, input); err != nil {
			return err
		}
		latest, err := Role().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		if latest.Snapshot.Version == workspace.Snapshot.Version || len(latest.Snapshot.Role.APIPermissions) != 1 || len(latest.Snapshot.Role.FieldPermissions) != 1 {
			return errors.New("permissions did not commit together")
		}
		input.Name = "must not overwrite"
		if err := Role().Edit(ctx, input); gerror.Code(err).Code() != consts.CodePermissionConflict {
			return fmt.Errorf("want conflict, got %v", err)
		}
		row, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Fields("name").One()
		if err != nil {
			return err
		}
		if row["name"].String() != latest.Snapshot.Role.Name {
			return errors.New("stale draft overwrote role")
		}
		input.Version = latest.Snapshot.Version
		input.CatalogVersion = "stale catalog"
		if err := Role().Edit(ctx, input); gerror.Code(err).Code() != consts.CodePermissionConflict {
			return errors.New("stale catalog accepted")
		}
		return nil
	})
}

// 保存角色权限只留一条操作日志：改前、改后的权限写进本次请求开始时预留的那一行，不另写一行；
// 拿不到预留的那一行时拒绝保存，权限保持原样。
func TestRolePermissionSaveWritesChangeIntoTheRequestLogPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		workspace, err := Role().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		granted := []string{"system:user.realName:readonly"}
		input := &model.RoleEditInput{Id: f.Role, Name: workspace.Snapshot.Role.Name, Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: DataScopeSelf, MenuIds: []int64{}, DeptIds: []int64{}, FieldPermissions: granted, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}
		// 真实请求出错时整个请求事务回滚；测试夹具共用一个事务，用保存点模拟这次回滚。
		rejected := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationNested}, func(ctx context.Context, _ gdb.TX) error {
			return Role().Edit(ctx, input)
		})
		if err := rejected; gerror.Code(err).Message() != "access.audit_unavailable" {
			return fmt.Errorf("saving without the request's operation log = %v, want access.audit_unavailable", err)
		}
		unchanged, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Fields("field_permissions").Value()
		if err != nil {
			return err
		}
		if !slices.Equal(unchanged.Strings(), workspace.Snapshot.Role.FieldPermissions) {
			return errors.New("a rejected save changed the role permissions")
		}

		ctx, logID, err := reserveOperationLogForTest(ctx, tx)
		if err != nil {
			return err
		}
		rowsBefore, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if err := Role().Edit(ctx, input); err != nil {
			return err
		}
		rowsAfter, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if rowsAfter != rowsBefore {
			return fmt.Errorf("operation log rows %d -> %d, want no extra row besides the request's", rowsBefore, rowsAfter)
		}
		change, err := dao.SysLog.Ctx(ctx).TX(tx).Where(do.SysLog{Id: logID, TenantId: consts.DefaultTenantId}).Fields("change_detail").Value()
		if err != nil {
			return err
		}
		detail := gjson.New(change.String())
		if got := detail.Get("before.Role.FieldPermissions").Strings(); !slices.Equal(got, workspace.Snapshot.Role.FieldPermissions) {
			return fmt.Errorf("before = %v, want %v (change %s)", got, workspace.Snapshot.Role.FieldPermissions, change.String())
		}
		if got := detail.Get("after.Role.FieldPermissions").Strings(); !slices.Equal(got, granted) {
			return fmt.Errorf("after = %v, want %v (change %s)", got, granted, change.String())
		}
		return nil
	})
}

// reserveOperationLogForTest 模拟操作日志中间层：修改请求开始时先写一行「结果待确认」，把编号交给业务。
func reserveOperationLogForTest(ctx context.Context, tx gdb.TX) (context.Context, int64, error) {
	id := utility.GenID()
	_, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: id, TenantId: consts.DefaultTenantId, Method: "POST", Url: "/api/v1/admin/role/permissions", Status: 3}).Insert()
	return bizctx.WithValues(ctx, bizctx.Values{OperationLogID: id}), id, err
}

func TestFieldWritePreservesOmittedAndRejectsTamperedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		policy := fieldpolicy.New([]string{"system:user.realName:readonly"})
		restricted := fieldpolicy.With(ctx, policy, "system:user")
		route := fieldpolicy.Catalog.Routes["POST /admin/user/edit"]
		restored, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "username": f.Username})
		if err != nil {
			return err
		}
		if restored["realName"] != "删除回归用户" {
			return fmt.Errorf("omitted field not restored: %v", restored["realName"])
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		server := g.Server(fmt.Sprintf("field-binding-%d", f.User))
		server.SetDumpRouterMap(false)
		if err := server.SetListener(listener); err != nil {
			_ = listener.Close()
			return err
		}
		server.BindMiddleware("/*", func(r *ghttp.Request) { r.SetParamMap(restored); r.Middleware.Next() })
		server.BindHandler("/bind", func(r *ghttp.Request) {
			var bound struct {
				RealName string `json:"realName"`
				Username string `json:"username"`
			}
			if err := r.Parse(&bound); err != nil {
				r.SetError(err)
				return
			}
			if bound.RealName != "删除回归用户" || bound.Username != "allowed-change" {
				r.SetError(errors.New("GoFrame binding lost restored fields"))
				return
			}
			r.Response.Write("preserved")
		})
		if err := server.Start(); err != nil {
			_ = listener.Close()
			return err
		}
		defer server.Shutdown()
		client := http.Client{Timeout: 3 * time.Second}
		response, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/bind", server.GetListenedPort()), "application/json", strings.NewReader(`{"username":"allowed-change"}`))
		if err != nil {
			return err
		}
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil {
			return err
		}
		if response.StatusCode != http.StatusOK || string(body) != "preserved" {
			return errors.New("HTTP DTO binding did not preserve omitted field")
		}

		if _, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "realName": "forged"}); err == nil {
			return errors.New("read-only change accepted")
		}
		if _, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "realName": "删除回归用户"}); err != nil {
			return err
		}
		return nil
	})
}

func TestFieldExportRevocationAndAliasSourcesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if err := CheckExportFieldRefs(ctx, []string{"system:user.email"}); err == nil {
			return errors.New("hidden email export allowed")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{f.Role, f.OldRole}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.email:readonly"})}).Update(); err != nil {
			return err
		}
		if err := CheckExportFieldRefs(ctx, []string{"system:user.email"}); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.email:hidden"})}).Update(); err != nil {
			return err
		}
		if err := CheckExportFieldRefs(ctx, []string{"system:user.email"}); err == nil {
			return errors.New("old export still downloadable after revoke")
		}
		return nil
	})
}
