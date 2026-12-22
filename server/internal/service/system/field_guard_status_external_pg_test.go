package system_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	rolectrl "vogo/internal/controller/admin/system/role"
	userctrl "vogo/internal/controller/admin/system/user"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/middleware"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 端到端复现：状态字段对操作人只读时，经真实的字段权限中间件、GoFrame 绑定、控制器和服务修改状态。
// 把参数名写成 idſ/ſtatus（GoFrame 按 Unicode 折叠绑定到 Ids/Status），或用 ?ids=目标&ids=诱饵 让守卫只
// 比对最后一个诱饵记录，都必须在进入服务前被拒绝，目标记录的状态保持不变。
func TestReadOnlyStatusCannotBeChangedThroughParameterSpellingsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		actorRole, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
		if err != nil {
			return err
		}
		if _, err = dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: actorRole.Int64(), TenantId: consts.DefaultTenantId}).
			Data(do.AdminRole{FieldPermissions: gjson.New(statusGuardFieldPermissions)}).Update(); err != nil {
			return err
		}
		targetUser, decoyUser, err := insertStatusUsers(ctx, tx, actorRole.Int64())
		if err != nil {
			return err
		}
		targetRole, decoyRole, err := insertStatusRoles(ctx, tx)
		if err != nil {
			return err
		}
		baseURL, shutdown, err := serveStatusRoutes(tx, f)
		if err != nil {
			return err
		}
		defer shutdown()

		// wantCode 为 0 表示请求应当成功；对照组证明守卫对规范写法生效，正常请求不受影响。
		type attempt struct {
			name, path, query, body string
			table                   string
			target                  int64
			wantCode                int
		}
		attempts := []attempt{
			{"user unicode alias", "/user/status", "", fmt.Sprintf(`{"idſ":["%d"],"ſtatus":1}`, targetUser), "admin_user", targetUser, consts.CodeParamInvalid},
			{"user repeated query", "/user/status", fmt.Sprintf("ids=%d&ids=%d", targetUser, decoyUser), `{"status":1}`, "admin_user", targetUser, consts.CodeParamInvalid},
			{"role unicode alias", "/role/status", "", fmt.Sprintf(`{"idſ":["%d"],"ſtatus":1}`, targetRole), "admin_role", targetRole, consts.CodeParamInvalid},
			{"role repeated query", "/role/status", fmt.Sprintf("ids=%d&ids=%d", targetRole, decoyRole), `{"status":1}`, "admin_role", targetRole, consts.CodeParamInvalid},
			{"user canonical change", "/user/status", "", fmt.Sprintf(`{"ids":["%d"],"status":1}`, targetUser), "admin_user", targetUser, consts.CodeNoPermission},
			{"role canonical change", "/role/status", "", fmt.Sprintf(`{"ids":["%d"],"status":1}`, targetRole), "admin_role", targetRole, consts.CodeNoPermission},
			{"user unchanged status", "/user/status", "", fmt.Sprintf(`{"ids":["%d"],"status":2}`, targetUser), "admin_user", targetUser, 0},
			{"role unchanged status", "/role/status", "", fmt.Sprintf(`{"ids":["%d"],"status":2}`, targetRole), "admin_role", targetRole, 0},
		}
		failures := []string{}
		for _, a := range attempts {
			if _, err := tx.Exec(fmt.Sprintf("UPDATE %s SET status = 2 WHERE id = $1", a.table), a.target); err != nil {
				return err
			}
			url := baseURL + "/api/v1/admin" + a.path
			if a.query != "" {
				url += "?" + a.query
			}
			response, err := (&http.Client{Timeout: 10 * time.Second}).Post(url, "application/json", strings.NewReader(a.body))
			if err != nil {
				return err
			}
			data, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			status, err := tx.GetValue(fmt.Sprintf("SELECT status FROM %s WHERE id = $1", a.table), a.target)
			if err != nil {
				return err
			}
			outcome := string(data)
			wantPrefix := fmt.Sprintf("error %d:", a.wantCode)
			matched := strings.HasPrefix(outcome, wantPrefix)
			if a.wantCode == 0 {
				matched = !strings.HasPrefix(outcome, "error ")
			}
			if status.Int() != 2 || !matched {
				failures = append(failures, fmt.Sprintf("%s: read-only status became %d, response %s", a.name, status.Int(), outcome))
			}
		}
		if len(failures) > 0 {
			return errors.New(strings.Join(failures, "\n"))
		}
		return nil
	})
}

// statusGuardFieldPermissions 让操作人只能查看、不能修改账号和角色的状态。
var statusGuardFieldPermissions = []string{"system:user.status:readonly", "system:role.status:readonly"}

// insertStatusUsers 新建一个已停用的目标账号和一个已启用的诱饵账号，与操作人同角色，权限不超出操作人。
func insertStatusUsers(ctx context.Context, tx gdb.TX, roleID int64) (target, decoy int64, err error) {
	target, decoy = snowflake.GenID(), snowflake.GenID()
	for id, status := range map[int64]int{target: 2, decoy: 1} {
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("status_guard_%d", id), Password: "unusable-test-hash", RealName: "状态守卫", Status: status}).Insert(); err != nil {
			return 0, 0, err
		}
		if _, err = dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: id, PrimaryDeptId: 0, PrimaryMode: "pending"}).Insert(); err != nil {
			return 0, 0, err
		}
		if _, err = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: id, RoleId: roleID}).Insert(); err != nil {
			return 0, 0, err
		}
	}
	return target, decoy, nil
}

// insertStatusRoles 新建一个已停用的目标角色和一个已启用的诱饵角色，都没有成员，字段权限与操作人相同。
func insertStatusRoles(ctx context.Context, tx gdb.TX) (target, decoy int64, err error) {
	target, decoy = snowflake.GenID(), snowflake.GenID()
	for id, status := range map[int64]int{target: 2, decoy: 1} {
		if _, err = dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: id, TenantId: consts.DefaultTenantId, Name: "状态守卫", Code: fmt.Sprintf("status_guard_%d", id), DataScope: systemaccess.DataScopeSelf, Status: status, FieldPermissions: gjson.New(statusGuardFieldPermissions)}).Insert(); err != nil {
			return 0, 0, err
		}
	}
	return target, decoy, nil
}

// serveStatusRoutes 按生产顺序挂上真实的字段权限中间件和控制器；请求上下文沿用夹具事务和操作人，
// 代替登录与租户解析中间件。
func serveStatusRoutes(tx gdb.TX, f bizfixture.Fixture) (string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	server.SetErrorLogEnabled(false)
	if err = server.SetListener(listener); err != nil {
		_ = listener.Close()
		return "", nil, err
	}
	server.Group("/api/v1/admin", func(group *ghttp.RouterGroup) {
		group.Middleware(func(r *ghttp.Request) {
			r.Middleware.Next()
			if err := r.GetError(); err != nil {
				r.Response.ClearBuffer()
				r.Response.Status = http.StatusOK
				r.Response.Write(fmt.Sprintf("error %d: %s", gerror.Code(err).Code(), err.Error()))
			}
		}, func(r *ghttp.Request) {
			// 夹具事务会记住最近一次使用的上下文；请求结束后上下文被取消，测试随后还要用这个事务读库。
			requestCtx := gdb.WithTX(context.WithoutCancel(r.GetCtx()), tx)
			r.SetCtx(bizctx.WithValues(requestCtx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor}))
			r.Middleware.Next()
		}, middleware.FieldPermission)
		group.Group("/user", func(group *ghttp.RouterGroup) { group.Bind(userctrl.NewV1().Status) })
		group.Group("/role", func(group *ghttp.RouterGroup) { group.Bind(rolectrl.NewV1().Status) })
	})
	if err = server.Start(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort()), func() { _ = server.Shutdown() }, nil
}
