package service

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
	"github.com/gogf/gf/v2/os/gtime"
	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

func TestRoleWorkspaceCanonicalizesLegacyFieldGrantsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		legacy := []string{"system:dept..leader:hidden", "system:dept.leader:editable"}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New(legacy)}).Update(); err != nil {
			return err
		}
		workspace, err := Role().PermissionWorkspace(ctx, f.role)
		if err != nil {
			return err
		}
		if !slices.Equal(workspace.Snapshot.Role.FieldPermissions, []string{"system:dept.leader:hidden"}) {
			return fmt.Errorf("workspace lost the restrictive legacy grant: %v", workspace.Snapshot.Role.FieldPermissions)
		}
		input := &model.RoleEditInput{Id: f.role, Name: workspace.Snapshot.Role.Name, Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: DataScopeSelf, FieldPermissions: legacy, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}
		if err := Role().Edit(ctx, input); err != nil {
			return err
		}
		stored, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Fields("field_permissions").Value()
		if err != nil {
			return err
		}
		if !slices.Equal(stored.Strings(), []string{"system:dept.leader:hidden"}) {
			return fmt.Errorf("legacy grant was not saved canonically: %v", stored.Strings())
		}
		return nil
	})
}

func TestRoleWorkspaceAtomicSaveAndStaleVersionPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		group, err := OpenAPIManagement().SaveGroup(ctx, model.OpenAPIGroupInput{Code: fmt.Sprintf("workspace-%d", f.role), Name: "Workspace test", Status: 1})
		if err != nil {
			return err
		}
		existing, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Code: OpenAPIConfigRead}).Fields("id").Value()
		if err != nil {
			return err
		}
		if _, err := OpenAPIManagement().SaveAPI(ctx, model.OpenAPIRegistrationInput{Id: existing.Int64(), Code: OpenAPIConfigRead, Name: "Workspace test", GroupId: group, AuthMode: "token", Status: 1}); err != nil {
			return err
		}
		workspace, err := Role().PermissionWorkspace(ctx, f.role)
		if err != nil {
			return err
		}
		input := &model.RoleEditInput{Id: f.role, Name: "权限回归", Code: workspace.Snapshot.Role.Code, Status: 1, DataScope: DataScopeSelf, MenuIds: []int64{}, DeptIds: []int64{}, FieldPermissions: []string{"system:user.realName:readonly"}, APIPermissions: []string{OpenAPIConfigRead}, Version: workspace.Snapshot.Version, CatalogVersion: workspace.CatalogVersion}
		if err := Role().Edit(ctx, input); err != nil {
			return err
		}
		latest, err := Role().PermissionWorkspace(ctx, f.role)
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
		row, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Fields("name").One()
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
func TestOpenAPIRoleRevocationTenantExpiryAndLegacyPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		update := func(values do.AdminRole) error {
			_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Data(values).Update()
			return err
		}
		if err := update(do.AdminRole{ApiPermissions: gjson.New([]string{OpenAPIConfigRead})}); err != nil {
			return err
		}
		if err := CheckOpenAPIRoleTx(ctx, tx, consts.DefaultTenantId, f.role, OpenAPIConfigRead); err != nil {
			return err
		}
		for _, check := range []struct {
			tenant string
			role   int64
			code   string
		}{{"another-tenant", f.role, OpenAPIConfigRead}, {consts.DefaultTenantId, f.role, OpenAPIJobTrigger}, {consts.DefaultTenantId, utility.GenID(), OpenAPIConfigRead}} {
			if CheckOpenAPIRoleTx(ctx, tx, check.tenant, check.role, check.code) == nil {
				return errors.New("API role boundary failed")
			}
		}
		for _, change := range []do.AdminRole{{Status: 0}, {Status: 1, ValidUntil: gtime.NewFromTime(time.Now().Add(-time.Hour))}, {ValidUntil: gtime.NewFromTime(time.Now().Add(time.Hour)), ApiPermissions: gjson.New([]string{})}} {
			if err := update(change); err != nil {
				return err
			}
			if CheckOpenAPIRoleTx(ctx, tx, consts.DefaultTenantId, f.role, OpenAPIConfigRead) == nil {
				return errors.New("revoked API permission still works")
			}
		}
		if CheckOpenAPIRoleTx(ctx, tx, consts.DefaultTenantId, 0, OpenAPIConfigRead) != nil {
			return errors.New("legacy credential changed without binding")
		}
		if EnsureOpenAPIRoleBindingTx(ctx, tx, consts.DefaultTenantId, 0) == nil {
			return errors.New("new legacy binding allowed")
		}
		return nil
	})
}
func TestFieldWritePreservesOmittedAndRejectsTamperedPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		policy := fieldpolicy.New([]string{"system:user.realName:readonly"})
		restricted := fieldpolicy.With(ctx, policy, "system:user")
		route := fieldpolicy.Catalog.Routes["POST /admin/user/edit"]
		restored, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.user), "username": f.username})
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
		server := g.Server(fmt.Sprintf("field-binding-%d", f.user))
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

		if _, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.user), "realName": "forged"}); err == nil {
			return errors.New("read-only change accepted")
		}
		if _, err := PrepareFieldParams(restricted, route, map[string]any{"id": fmt.Sprint(f.user), "realName": "删除回归用户"}); err != nil {
			return err
		}
		return nil
	})
}

func TestReadonlyQuotaCannotBeChangedOrClearedPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		key := fmt.Sprintf("permission_%d", f.role)
		if _, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Data(do.TenantQuota{Id: fmt.Sprint(utility.GenID()), TenantId: consts.DefaultTenantId, QuotaKey: key, QuotaValue: 17}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", f.role).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"tenant:quota.quotaValue:readonly"})}).Update(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.user})
		changed := int64(18)
		for _, value := range []*int64{&changed, nil} {
			if err := Tenant().QuotaEdit(ctx, &model.TenantQuotaEditInput{TenantId: consts.DefaultTenantId, Quotas: []model.TenantQuotaParam{{Key: key, Value: value}}}); err == nil {
				return errors.New("readonly quota changed")
			}
		}
		row, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Where(do.TenantQuota{TenantId: consts.DefaultTenantId, QuotaKey: key}).One()
		if err != nil {
			return err
		}
		if row["quota_value"].Int64() != 17 {
			return errors.New("denied quota write persisted")
		}
		return nil
	})
}
func TestFieldExportRevocationAndAliasSourcesPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.user})
		if err := checkExportFieldRefs(ctx, []string{"system:user.email"}); err == nil {
			return errors.New("hidden email export allowed")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{f.role, f.oldRole}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.email:readonly"})}).Update(); err != nil {
			return err
		}
		if err := checkExportFieldRefs(ctx, []string{"system:user.email"}); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: f.role, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New([]string{"system:user.email:hidden"})}).Update(); err != nil {
			return err
		}
		if err := checkExportFieldRefs(ctx, []string{"system:user.email"}); err == nil {
			return errors.New("old export still downloadable after revoke")
		}
		return nil
	})
}
