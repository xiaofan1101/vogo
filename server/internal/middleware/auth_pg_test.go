package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/browsersession"
	"vogo/internal/library/token"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

const (
	// adminAuthTestSecret 是测试进程签发、校验后台访问令牌用的密钥。
	adminAuthTestSecret = "middleware-test-access-secret-0123456789"
	// adminSessionTTLSeconds 是测试会话的在线标记和令牌有效期。
	adminSessionTTLSeconds = 600
)

// configureAdminAuth 让测试进程按 SaaS 模式解析租户，并用测试密钥签发、校验后台访问令牌。
func configureAdminAuth(t *testing.T) {
	t.Helper()
	adapter, err := gcfg.NewAdapterContent(`{"tenant":{"mode":"saas"},"jwt":{"accessSecret":"` + adminAuthTestSecret + `"}}`)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// adminAccount 是已提交测试租户里的操作人；测试结束删掉它的会话版本和在线标记。
type adminAccount struct {
	tenant   bizfixture.CommittedTenant
	username string
}

func newAdminAccount(t *testing.T) adminAccount {
	t.Helper()
	ct := bizfixture.NewCommittedTenant(t)
	t.Cleanup(func() {
		ctx := context.Background()
		if err := systemsession.New().CleanupSession(ctx, ct.ID, ct.Actor); err != nil {
			t.Errorf("cleanup online sessions: %v", err)
		}
		if _, err := g.DB().Exec(ctx, "DELETE FROM shared.auth_session_version WHERE tenant_id = $1", ct.ID); err != nil {
			t.Errorf("cleanup session versions: %v", err)
		}
	})
	return adminAccount{tenant: ct, username: fmt.Sprintf("tenant_admin_%d", ct.Actor)}
}

// sessionVersion 返回账号当前的数据库会话版本；bump 为 true 时先递增，相当于改密、停用等让已签发令牌失效的操作。
func (a adminAccount) sessionVersion(t *testing.T, bump bool) int64 {
	t.Helper()
	var version int64
	a.tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		if bump {
			if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, a.tenant.ID, a.tenant.Actor); err != nil {
				return err
			}
		}
		current, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, a.tenant.ID, a.tenant.Actor)
		version = current
		return err
	})
	return version
}

// adminSession 是一次登录：Redis 里有它的在线标记，令牌绑定登录时的数据库会话版本。
type adminSession struct {
	id    string
	token string
}

// login 按给定的会话版本登录：写在线标记并签发访问令牌。
func (a adminAccount) login(t *testing.T, version int64) adminSession {
	t.Helper()
	return a.loginWithRequest(t, version, 0)
}

func (a adminAccount) loginWithRequest(t *testing.T, version, requestID int64) adminSession {
	t.Helper()
	ctx := context.Background()
	session := adminSession{id: guid.S()}
	if err := systemsession.New().SaveSession(ctx, a.tenant.ID, a.tenant.Actor, session.id, a.username, "租户管理员",
		"127.0.0.1", "middleware-test", adminSessionTTLSeconds, false); err != nil {
		t.Fatal(err)
	}
	accessToken, err := token.GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, a.tenant.Actor, a.tenant.ID, a.username,
		session.id, version, requestID, adminSessionTTLSeconds)
	if err != nil {
		t.Fatal(err)
	}
	session.token = accessToken
	return session
}

// serveMiddlewares 起一个测试服务：GET / 依次经过 middlewares，再由 handler 处理；返回服务地址。
func serveMiddlewares(t *testing.T, handler ghttp.HandlerFunc, middlewares ...ghttp.HandlerFunc) string {
	t.Helper()
	return serveMiddlewarePath(t, "/", handler, middlewares...)
}

func serveMiddlewarePath(t *testing.T, path string, handler ghttp.HandlerFunc, middlewares ...ghttp.HandlerFunc) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(middlewares...)
		group.GET(path, handler)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d%s", server.GetListenedPort(), path)
}

// middlewareResponse 是测试服务的应答：处理器写出的正文，或者 ResponseHandler 包装的错误。
type middlewareResponse struct {
	status int
	body   string
	Code   int    `json:"code"`
	Reason string `json:"reason"`
}

// requestWithIdentity 带后台会话 Cookie 和 X-Tenant-Id（为空时不带）访问 url。
func requestWithIdentity(t *testing.T, url, accessToken, tenantID string) middlewareResponse {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if accessToken != "" {
		request.AddCookie(&http.Cookie{Name: browsersession.Admin.CookieName(request, "session"), Value: accessToken})
	}
	if tenantID != "" {
		request.Header.Set("X-Tenant-Id", tenantID)
	}
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	result := middlewareResponse{status: response.StatusCode, body: string(body)}
	// 处理器直接写出的正文不是 JSON，这时 Code、Reason 留空，断言看 status 和 body。
	_ = json.Unmarshal(body, &result)
	return result
}

// writeBusinessIdentity 写出处理器看到的业务上下文身份。
func writeBusinessIdentity(r *ghttp.Request) {
	values := bizctx.Current(r.GetCtx())
	r.Response.Write(fmt.Sprintf("%s|%d|%s", values.TenantID, values.UserID, values.Username))
}

// 后台认证通过后，令牌里的租户、账号和用户名要同步进业务上下文：服务只从 bizctx 读身份，没同步时服务看到的是匿名请求，
// 数据范围、操作日志和按账号的限制都会失效。
func TestAdminAuthSynchronizesTokenIdentityIntoBusinessContextPostgres(t *testing.T) {
	configureAdminAuth(t)
	account := newAdminAccount(t)
	session := account.login(t, account.sessionVersion(t, false))
	url := serveMiddlewares(t, writeBusinessIdentity, ResponseHandler, AdminAuth)

	got := requestWithIdentity(t, url, session.token, "")
	want := fmt.Sprintf("%s|%d|%s", account.tenant.ID, account.tenant.Actor, account.username)
	if got.status != http.StatusOK || got.body != want {
		t.Fatalf("business identity after AdminAuth = %d %q, want %q", got.status, got.body, want)
	}
}

// 同一个浏览器 Cookie 在授权后可用，撤权后立即被拒，权限判断不得依赖登录时的角色快照。
func TestAdminCookieFollowsCurrentRolePermissionsPostgres(t *testing.T) {
	configureAdminAuth(t)
	account := newAdminAccount(t)
	session := account.login(t, account.sessionVersion(t, false))
	url := serveMiddlewarePath(t, "/api/v1/admin/user/list", func(r *ghttp.Request) { r.Response.Write("ok") },
		BusinessContext, ResponseHandler, AdminBrowser, AdminAuth, TenantResolver, AccountGuard, Permission)
	check := func(status int) {
		t.Helper()
		got := requestWithIdentity(t, url, session.token, "")
		if got.status != status || (status == http.StatusOK && got.body != "ok") || (status == http.StatusForbidden && got.Reason != "access.forbidden") {
			t.Fatalf("cookie authorization got %d %q, want %d", got.status, got.body, status)
		}
	}
	check(http.StatusForbidden)
	tenant := account.tenant
	id := snowflake.GenID()
	tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{
			Id: id, TenantId: tenant.ID, Name: "CookieRoleTest", Title: "会话授权检查", AuthCode: "system:user:list", Type: systemaccess.MenuTypeButton, Status: consts.StatusEnabled, Pid: 0, Level: 1, TreePath: "0/",
		}).Insert(); err != nil {
			return err
		}
		_, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: tenant.ID, RoleId: tenant.AdminRole, MenuId: id}).Insert()
		return err
	})
	check(http.StatusOK)
	tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenant.ID, RoleId: tenant.AdminRole, MenuId: id}).Delete()
		return err
	})
	check(http.StatusForbidden)
}
