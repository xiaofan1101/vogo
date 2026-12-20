package role

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/test/bizfixture"
)

func TestRoleWorkspaceRejectsRetiredFieldGrantsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		workspace, err := New().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		input := &model.RoleUpdateInput{Id: f.Role, RoleCreateInput: model.RoleCreateInput{Name: workspace.Snapshot.Role.Name, Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: systemaccess.DataScopeSelf, FieldPermissions: []string{"system:dept..leader:hidden"}, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}}
		if New().Update(ctx, input) == nil {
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
		existing, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Code: systemopenapi.OpenAPIConfigRead}).Fields("id").Value()
		if err != nil {
			return err
		}
		fields := model.OpenAPIRegistrationCreateInput{Code: systemopenapi.OpenAPIConfigRead, Name: "Workspace test", AuthMode: "token", Status: 1}
		registration := existing.Int64()
		if registration == 0 {
			_, err = systemopenapi.New().CreateAPI(ctx, fields)
		} else {
			_, err = systemopenapi.New().UpdateAPI(ctx, model.OpenAPIRegistrationUpdateInput{Id: registration, OpenAPIRegistrationCreateInput: fields})
		}
		if err != nil {
			return err
		}
		workspace, err := New().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		input := &model.RoleUpdateInput{Id: f.Role, RoleCreateInput: model.RoleCreateInput{Name: "权限回归", Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: systemaccess.DataScopeSelf, MenuIds: []int64{}, DeptIds: []int64{}, FieldPermissions: []string{"system:user.realName:readonly"}, APIPermissions: []string{systemopenapi.OpenAPIConfigRead}, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}}
		if err := New().Update(ctx, input); err != nil {
			return err
		}
		latest, err := New().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		if latest.Snapshot.Version == workspace.Snapshot.Version || len(latest.Snapshot.Role.APIPermissions) != 1 || len(latest.Snapshot.Role.FieldPermissions) != 1 {
			return errors.New("permissions did not commit together")
		}
		input.Name = "must not overwrite"
		if err := New().Update(ctx, input); gerror.Code(err).Code() != consts.CodePermissionConflict {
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
		if err := New().Update(ctx, input); gerror.Code(err).Code() != consts.CodePermissionConflict {
			return errors.New("stale catalog accepted")
		}
		return nil
	})
}

// 保存角色权限只由操作日志中间件写一条日志：改前、改后的完整权限交给本次请求，请求成功时写进这一行；
// 不经过中间件的调用在动手前就拒绝，权限保持原样。
func TestRolePermissionSaveHandsTheChangeToTheRequestLogPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		workspace, err := New().PermissionWorkspace(ctx, f.Role)
		if err != nil {
			return err
		}
		granted := []string{"system:user.realName:readonly"}
		input := &model.RoleUpdateInput{Id: f.Role, RoleCreateInput: model.RoleCreateInput{Name: workspace.Snapshot.Role.Name, Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: systemaccess.DataScopeSelf, MenuIds: []int64{}, DeptIds: []int64{}, FieldPermissions: granted, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}}
		outsideRequest := bizctx.WithValues(context.Background(), bizctx.Current(ctx))
		if err := New().Update(outsideRequest, input); gerror.Code(err).Message() != "access.audit_unavailable" {
			return fmt.Errorf("saving outside an audited request = %v, want access.audit_unavailable", err)
		}

		if err := New().Update(ctx, input); err != nil {
			return err
		}
		changes := f.OperationLog.Changes()
		if len(changes) != 1 || changes[0].Type != "role" || changes[0].Action != "permissions" || changes[0].Id != strconv.FormatInt(f.Role, 10) {
			return fmt.Errorf("changes = %+v, want one role permission change", changes)
		}
		before, after := gjson.New(string(changes[0].Before)), gjson.New(string(changes[0].After))
		if got := before.Get("Role.FieldPermissions").Strings(); !slices.Equal(got, workspace.Snapshot.Role.FieldPermissions) {
			return fmt.Errorf("before = %v, want %v", got, workspace.Snapshot.Role.FieldPermissions)
		}
		if got := after.Get("Role.FieldPermissions").Strings(); !slices.Equal(got, granted) {
			return fmt.Errorf("after = %v, want %v", got, granted)
		}
		return nil
	})
}

func TestFieldWritePreservesOmittedAndRejectsTamperedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		policy := fieldpolicy.New([]string{"system:user.realName:readonly"})
		restricted := fieldpolicy.With(ctx, policy, "system:user")
		route := fieldpolicy.Catalog.Routes["POST /admin/user/update"]
		restored, err := systemaccess.PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "username": f.Username})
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

		if _, err := systemaccess.PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "realName": "forged"}); err == nil {
			return errors.New("read-only change accepted")
		}
		if _, err := systemaccess.PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.User), "realName": "删除回归用户"}); err != nil {
			return err
		}
		return nil
	})
}

func TestFieldExportRevocationAndAliasSourcesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if err := systemaccess.CheckExportFieldRefs(ctx, []string{"system:user.email"}); err == nil {
			return errors.New("hidden email export allowed")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{f.Role, f.OldRole}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.email:readonly"})}).Update(); err != nil {
			return err
		}
		if err := systemaccess.CheckExportFieldRefs(ctx, []string{"system:user.email"}); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.Role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.email:hidden"})}).Update(); err != nil {
			return err
		}
		if err := systemaccess.CheckExportFieldRefs(ctx, []string{"system:user.email"}); err == nil {
			return errors.New("old export still downloadable after revoke")
		}
		return nil
	})
}
