package middleware

import (
	"context"
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/pgtest"
)

// serveAccountGuard 按后台路由的顺序挂上认证、租户解析和账号守卫，通过时应答 ok。
func serveAccountGuard(t *testing.T) string {
	t.Helper()
	return serveMiddlewares(t, func(r *ghttp.Request) { r.Response.Write("ok") }, ResponseHandler, AdminAuth, TenantResolver, AccountGuard)
}

// assertSessionExpired 确认请求按会话过期拒绝。
func assertSessionExpired(t *testing.T, got middlewareResponse) {
	t.Helper()
	if got.Code != consts.CodeNotLoggedIn || got.Reason != "auth.session_expired" {
		t.Errorf("request = %d %q, want code %d reason auth.session_expired", got.status, got.body, consts.CodeNotLoggedIn)
	}
}

// 令牌里的会话版本由后台认证带给账号守卫，账号守卫拿它和数据库里的会话版本比对：版本一致的令牌可用；改密、停用等操作
// 递增数据库版本后，之前签发的令牌即使还在有效期内、在线标记也还在，也要按会话过期拒绝。
func TestAccountGuardRejectsTokensFromAnOlderSessionVersionPostgres(t *testing.T) {
	configureAdminAuth(t)
	account := newAdminAccount(t)
	session := account.login(t, account.sessionVersion(t, false))
	url := serveAccountGuard(t)

	if got := requestWithIdentity(t, url, session.token, ""); got.status != http.StatusOK || got.body != "ok" {
		t.Fatalf("a token of the current session version was rejected: %d %q", got.status, got.body)
	}
	account.sessionVersion(t, true)
	assertSessionExpired(t, requestWithIdentity(t, url, session.token, ""))
}

// 查账号时数据库出错按内部错误返回，不能回 401：前端收到 401 会清掉登录状态，数据库抖动一次在线的人就全部退出。
func TestAccountGuardKeepsSessionsWhenTheDatabaseFailsPostgres(t *testing.T) {
	configureAdminAuth(t)
	account := newAdminAccount(t)
	session := account.login(t, account.sessionVersion(t, false))
	url := serveMiddlewares(t, func(r *ghttp.Request) { r.Response.Write("ok") }, ResponseHandler, AdminAuth, TenantResolver, func(r *ghttp.Request) {
		ctx, cancel := context.WithCancel(r.GetCtx())
		cancel()
		r.SetCtx(ctx)
		r.Middleware.Next()
	}, AccountGuard)

	if got := requestWithIdentity(t, url, session.token, ""); got.status != http.StatusInternalServerError || got.Code == consts.CodeNotLoggedIn {
		t.Fatalf("a database failure must not end the session: %d %q", got.status, got.body)
	}
}

func TestAccountGuardAppliesManualChangeOnlyToMatchingSessionsPostgres(t *testing.T) {
	configureAdminAuth(t)
	account := newAdminAccount(t)
	version := account.sessionVersion(t, false)
	url := serveAccountGuard(t)
	old := account.login(t, version)
	set := func(requestID int64) {
		account.tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: account.tenant.ID, Id: account.tenant.Actor}).Data(do.AdminUser{PasswordChangeRequestId: requestID}).Update()
			return err
		})
	}
	set(12)
	current := account.loginWithRequest(t, version, 12)
	if got := requestWithIdentity(t, url, old.token, ""); got.body != "ok" {
		t.Fatalf("earlier session was interrupted: %s", got.body)
	}
	if got := requestWithIdentity(t, url, current.token, ""); got.Code != consts.CodeNoPermission || got.Reason != "access.password_change_requested" {
		t.Fatalf("expected password change gate: %s", got.body)
	}
	set(0)
	if got := requestWithIdentity(t, url, current.token, ""); got.body != "ok" {
		t.Fatalf("cancellation ignored: %s", got.body)
	}
}

// 会话版本过期的旧请求只清理它自己的在线标记，不能把同账号在版本递增后重新登录的新会话一起踢掉。
func TestStaleSessionVersionRemovesOnlyItsOwnMarkerPostgres(t *testing.T) {
	configureAdminAuth(t)
	account := newAdminAccount(t)
	stale := account.login(t, account.sessionVersion(t, false))
	fresh := account.login(t, account.sessionVersion(t, true))
	url := serveAccountGuard(t)

	assertSessionExpired(t, requestWithIdentity(t, url, stale.token, ""))
	ctx := context.Background()
	if active, err := systemsession.New().MatchSession(ctx, account.tenant.ID, account.tenant.Actor, stale.id); err != nil || active {
		t.Error("the stale session kept its online marker")
	}
	if active, err := systemsession.New().MatchSession(ctx, account.tenant.ID, account.tenant.Actor, fresh.id); err != nil || !active {
		t.Error("rejecting the stale session removed the new session's online marker")
	}
	if got := requestWithIdentity(t, url, fresh.token, ""); got.status != http.StatusOK || got.body != "ok" {
		t.Errorf("the new session was rejected after the stale one: %d %q", got.status, got.body)
	}
}

// 接口要求的权限码必须在初始化后的平台租户里有对应的菜单或按钮（回收站权限由初始化 SQL 按资源批量生成），
// 否则除平台超级管理员外无法授予任何角色。测试库由当前的 public.sql、shared.sql 初始化。
func TestRoutePermissionCodesAreSeededPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	codes, err := g.DB().GetArray(context.Background(), `SELECT DISTINCT auth_code FROM shared.admin_menu
		WHERE tenant_id = $1 AND deleted_at IS NULL AND auth_code <> ''`, consts.DefaultTenantId)
	if err != nil {
		t.Fatal(err)
	}
	seeded := make(map[string]bool, len(codes))
	for _, code := range codes {
		seeded[code.String()] = true
	}
	permissionRulesMu.RLock()
	defer permissionRulesMu.RUnlock()
	for route, rule := range permissionRules {
		for _, code := range rule.codes {
			if code != "" && !seeded[code] {
				t.Errorf("%s requires %s, which has no seeded menu or button", route, code)
			}
		}
	}
}
