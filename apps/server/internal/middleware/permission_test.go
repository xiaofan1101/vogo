package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/api/admin/system"
	recyclecatalog "vogo/internal/library/recyclecatalog"
	systemconfig "vogo/internal/service/system/config"
)

func TestPermissionCodesForRoute(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/user/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/delete", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:delete"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/package/status", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:package:status"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/user/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/unlock", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:unlock"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/user/lock", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:lock"})

		_, ok = permissionCodesForRoute(http.MethodPost, "/admin/account-lock/unlock", false)
		t.Assert(ok, false)
	})
}

func TestGeneratedPermissionRuleCanBeRegistered(t *testing.T) {
	key := "GET /admin/generated/example/list"
	delete(permissionRules, key)
	t.Cleanup(func() { delete(permissionRules, key) })

	registerPermissionRule(http.MethodGet, "/admin/generated/example/list", permissionRule{
		codes: []string{"generated:example:list"},
	})
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/generated/example/list", false)
	if !ok {
		t.Fatal("generated route permission rule was not registered")
	}
	if len(codes) != 1 || codes[0] != "generated:example:list" {
		t.Fatalf("unexpected permission codes: %#v", codes)
	}
}

func TestPermissionPathsSupportApiV1AdminPrefix(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodGet, "/api/v1/admin/user/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:list"})

		t.Assert(isPermissionExemptRoute(http.MethodGet, "/api/v1/admin/user/info"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/api/v1/admin/menu/all"), true)
		t.Assert(isPlatformControlPath("/api/v1/admin/platform/tenant/list"), true)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/api/v1/admin/platform/tenant/list"), false)
	})
}

func TestPermissionCodesForExtendedRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, tc := range []struct {
			path string
			code string
		}{
			{"/admin/dept/status", "system:dept:edit"},
			{"/admin/role/members/add", "system:role:edit"},
			{"/admin/role/members/remove", "system:role:edit"},
			{"/admin/identity-source/delete", "system:identity-source:manage"},
			{"/admin/storage-config/edit", "system:storage-config:edit"},
			{"/admin/storage-config/default", "system:storage-config:edit"},
			{"/admin/storage-config/delete", "system:storage-config:delete"},
			{"/admin/storage-config/test", "system:storage-config:test"},
			{"/admin/cron/log/confirm", "system:cron:log-retry"},
			{"/admin/menu/status", "system:menu:edit"},
			{"/admin/cms/doc/category/status", "cms:doc:edit"},
			{"/admin/member/level/status", "member:level:edit"},
			{"/admin/member/group/status", "member:group:edit"},
			{"/admin/member/menu/status", "member:menu:manage"},
			{"/admin/config-center/apps/status", "config-center:app:manage"},
			{"/admin/config-center/items/status", "config-center:item:edit"},
			{"/admin/agent-manager/configurations/status", "agent-manager:configuration:manage"},
			{"/admin/job-center/agent-configurations/status", "job-center:configuration:manage"},
		} {
			codes, ok := permissionCodesForRoute(http.MethodPost, tc.path, false)
			t.Assert(ok, true)
			t.AssertIN(tc.code, codes)
		}

		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/dict-type/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/dict-type/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:dict-type:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/attachment/upload", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:upload"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/attachment/references", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/platform/gen/execute", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"dev:gen:execute"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/online/kick", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"monitor:online:kick"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/platform/commerce/payment/channel-list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"tenant:commerce:pay"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/attachment/sign-url", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:attachment:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/member/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:list"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/edit", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:add"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/edit", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:edit"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/avatar/upload", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:tenant-member:add", "member:tenant-member:edit"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/member/level/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{
			"member:level:list",
			"member:tenant-member:list",
			"member:tenant-member:add",
			"member:tenant-member:edit",
		})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cms/article/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:article:list"})

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cms/site", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:site:view"})
		for _, path := range []string{"/admin/cms/site/appearance", "/admin/cms/site/seo", "/admin/cms/site/section"} {
			codes, ok = permissionCodesForRoute(http.MethodPost, path, false)
			t.Assert(ok, true)
			t.Assert(codes, []string{"cms:site:edit"})
		}

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cron/log/list", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-list"})
		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/cron/log/detail", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-list"})
		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cron/log/retry", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-retry"})
		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cron/log/clear", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:cron:log-clear"})

		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/cron-log/list", false)
		t.Assert(ok, false)

		// 迁移状态、存储状态已删除，不再有对应路由。
		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/migration/list", false)
		t.Assert(ok, false)
		_, ok = permissionCodesForRoute(http.MethodGet, "/admin/system/storage", false)
		t.Assert(ok, false)

		codes, ok = permissionCodesForRoute(http.MethodGet, "/admin/monitor/overview", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"monitor:overview:view"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/member/balance/adjust", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"member:balance:adjust"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/export-task/create", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:export:create"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/sms/send", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"sms:send"})

		codes, ok = permissionCodesForRoute(http.MethodPost, "/admin/cms/doc/save", true)
		t.Assert(ok, true)
		t.Assert(codes, []string{"cms:doc:edit"})
	})
}

func TestPlatformControlPathRequiresDefaultTenant(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isPlatformControlPath("/admin/platform/tenant/list"), true)
		t.Assert(isPlatformControlPath("/admin/platform/package/list"), true)
		t.Assert(isPlatformControlPath("/admin/platform/gen/list"), true)
		t.Assert(isPlatformControlPath("/admin/tenant/list"), false)
		t.Assert(isPlatformControlPath("/admin/tenant/package/list"), false)
		t.Assert(isPlatformControlPath("/admin/gen/list"), false)
		t.Assert(isPlatformControlPath("/admin/user/list"), false)

		t.Assert(canAccessPlatformControlPath("default", "/admin/platform/tenant/list"), true)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/platform/tenant/list"), false)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/platform/gen/list"), false)
		t.Assert(isPlatformControlPath("/admin/platform/agent-manager/environments"), true)
		t.Assert(canAccessPlatformControlPath("tenant_a", "/admin/platform/agent-manager/environments"), false)
	})
}

func TestPlatformRuntimeEnvironmentRoutesReuseAgentManagerPermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		for _, tc := range []struct {
			method string
			path   string
			code   string
		}{
			{http.MethodGet, "/admin/platform/agent-manager/tenants/options", "agent-manager:environment:list"},
			{http.MethodGet, "/admin/platform/agent-manager/environments", "agent-manager:environment:list"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/save", "agent-manager:environment:manage"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/status", "agent-manager:environment:manage"},
			{http.MethodPost, "/admin/platform/agent-manager/environments/delete", "agent-manager:environment:manage"},
		} {
			codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
			t.Assert(ok, true)
			t.AssertIN(tc.code, codes)
		}
	})
}

func TestPermissionExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		// 字典选项是页面下拉框的公共数据，登录即可读取；字典管理接口仍需权限。
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/dict-data/options"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/dict-data/list"), false)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/auth/codes"), true)
		t.Assert(isPermissionExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
		t.Assert(isPermissionExemptRoute(http.MethodPost, "/admin/auth/unlock"), true)
		t.Assert(isPermissionExemptRoute(http.MethodPost, "/admin/user/change-password"), true)
		t.Assert(isPermissionExemptRoute(http.MethodGet, "/admin/user/list"), false)
	})
}

func TestProtectedRouteRequiresPermissionRule(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(requiresPermissionRule(http.MethodGet, "/admin/user/list"), true)
		t.Assert(requiresPermissionRule(http.MethodPost, "/admin/auth/logout"), false)
		t.Assert(requiresPermissionRule(http.MethodGet, "/admin/user/info"), false)
		t.Assert(requiresPermissionRule(http.MethodGet, "/admin/not-registered"), true)
	})
}

func TestForcePasswordChangeExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/auth/codes"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodPost, "/admin/auth/unlock"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodPost, "/admin/user/change-password"), true)
		t.Assert(isForcePasswordChangeExemptRoute(http.MethodGet, "/admin/user/list"), false)
	})
}

// 重置他人二次验证需要按钮权限；自己的二次验证管理不需要菜单权限，只要登录即可。
func TestUserMfaRoutePermissions(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		codes, ok := permissionCodesForRoute(http.MethodPost, "/admin/user/mfa/reset", false)
		t.Assert(ok, true)
		t.Assert(codes, []string{"system:user:resetMfa"})
		t.Assert(requiresPermissionRule(http.MethodPost, "/admin/user/mfa/reset"), true)
		for _, route := range [][2]string{
			{http.MethodGet, "/admin/user/mfa"},
			{http.MethodPost, "/admin/user/mfa/setup"},
			{http.MethodPost, "/admin/user/mfa/enable"},
			{http.MethodPost, "/admin/user/mfa/disable"},
			{http.MethodPost, "/admin/user/mfa/recovery-codes"},
		} {
			t.Assert(isPermissionExemptRoute(route[0], route[1]), true)
		}
	})
}

// 租户要求二次验证而账号尚未绑定时，只放行页面初始化、退出和绑定二次验证所需的接口，关闭、重置和其他业务接口都被拦截。
func TestMfaSetupExemptRoutes(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/user/info"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/menu/all"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/auth/logout"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/user/mfa"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/setup"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/enable"), true)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/disable"), false)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/recovery-codes"), false)
		t.Assert(isMfaSetupExemptRoute(http.MethodPost, "/admin/user/mfa/reset"), false)
		t.Assert(isMfaSetupExemptRoute(http.MethodGet, "/admin/user/list"), false)
	})
}

// 租户维护时管理员仍要能打开系统参数关掉维护；全局维护只有平台能关，租户只保留页面初始化和退出。
func TestMaintenanceAllowsOnlyWhatEachModeNeeds(t *testing.T) {
	tenantMaintenance := systemconfig.Maintenance{Enabled: true, Message: "租户维护中"}
	globalMaintenance := systemconfig.Maintenance{Enabled: true, Global: true, Message: "平台升级中"}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if !maintenanceAllows(tenantMaintenance, method, "/admin/config/settings") {
			t.Fatalf("%s /admin/config/settings must stay reachable during tenant maintenance", method)
		}
		if maintenanceAllows(globalMaintenance, method, "/admin/config/settings") {
			t.Fatalf("%s /admin/config/settings must be blocked during global maintenance", method)
		}
	}
	for _, state := range []systemconfig.Maintenance{tenantMaintenance, globalMaintenance} {
		if !maintenanceAllows(state, http.MethodGet, "/admin/user/info") || !maintenanceAllows(state, http.MethodPost, "/admin/auth/logout") {
			t.Fatalf("pages must still load and users must still log out during maintenance %+v", state)
		}
		// 必须先改初始密码的管理员不改密就进不了系统参数，也就关不掉租户维护。
		if !maintenanceAllows(state, http.MethodPost, "/admin/user/change-password") {
			t.Fatalf("a forced password change must stay possible during maintenance %+v", state)
		}
		if maintenanceAllows(state, http.MethodPost, "/admin/user/edit") {
			t.Fatalf("ordinary writes must stay blocked during maintenance %+v", state)
		}
	}
	if !maintenanceAllows(systemconfig.Maintenance{}, http.MethodPost, "/admin/user/edit") {
		t.Fatal("requests must pass when there is no maintenance")
	}
}

// 修复前环境和集群的增删改要求“管理配置应用”（config-center:app:manage），而菜单和权限目录把它们写在
// “管理环境集群及命名空间”（config-center:namespace:manage）名下：管理员照着菜单授权会判断错谁能改环境审批策略。
func TestConfigCenterEnvironmentAndClusterRoutesUseTheNamespaceManagePermission(t *testing.T) {
	for _, route := range []string{
		"/admin/config-center/environments/save", "/admin/config-center/environments/delete",
		"/admin/config-center/clusters/save", "/admin/config-center/clusters/delete",
	} {
		codes, ok := permissionCodesForRoute("POST", route, false)
		if !ok || len(codes) != 1 || codes[0] != "config-center:namespace:manage" {
			t.Errorf("%s must require config-center:namespace:manage, got %v", route, codes)
		}
	}
}

// GoFrame 绑定请求参数时不区分大小写并忽略 _ - 空格，权限判断必须按同样的规则识别记录编号，
// 否则只有「新增」权限的人可以把参数写成 Id 来修改已有数据。
func TestRecordIDIsRecognisedHoweverTheKeyIsSpelled(t *testing.T) {
	for _, key := range []string{"id", "Id", "ID", "i_d", "I-D", " id"} {
		if !requestCarriesRecordID(map[string]any{key: "123"}) {
			t.Fatalf("key %q must count as a record id", key)
		}
	}
	// 服务按 id > 0 判断编辑，"00"、负数、非数字都会被当成新建，权限也必须按新增要求。
	for _, params := range []map[string]any{{}, {"id": "0"}, {"id": ""}, {"ids": "1"}, {"pid": "5"},
		{"id": "00"}, {"id": "-1"}, {"id": -1}, {"id": "0.0"}, {"id": "abc"}} {
		if requestCarriesRecordID(params) {
			t.Fatalf("%v must not count as editing an existing record", params)
		}
	}
}

// 请求参数的值按 JSON 解码后的原始类型判断：绑定到 int64 时 true 会变成 1、1.5 会变成 1，
// 它们都在修改已有记录，必须按编辑要求权限。
func TestRecordIDFollowsBindingConversionOfRawValues(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  bool
	}{
		{name: "json true", value: true, want: true},
		{name: "json false", value: false, want: false},
		{name: "json number", value: json.Number("1"), want: true},
		{name: "json fraction", value: json.Number("1.5"), want: true},
		{name: "json fraction below one", value: json.Number("0.5"), want: false},
		{name: "json exponent", value: json.Number("1e3"), want: true},
		{name: "hex string", value: "0x10", want: true},
		{name: "plus sign", value: "+5", want: true},
		{name: "padded string binds to zero", value: " 5 ", want: false},
		{name: "json null", value: nil, want: false},
		{name: "array", value: []any{"1"}, want: false},
		{name: "object", value: map[string]any{"id": "3"}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := requestCarriesRecordID(map[string]any{"id": tc.value}); got != tc.want {
				t.Fatalf("requestCarriesRecordID(id=%#v) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}

type recordIDBindingReq struct {
	Id int64 `json:"id"`
}

// 权限判断与真实的请求绑定必须一致：绑定后 id > 0（服务按编辑处理）时一定要求编辑权限，
// 绑定后 id <= 0（服务按新增处理）时只要求新增权限。
func TestRecordIDDetectionMatchesRequestBinding(t *testing.T) {
	baseURL := serveRecordIDBinding(t)
	client := http.Client{Timeout: 3 * time.Second}
	jsonBodies := []string{
		`{"id":true}`, `{"Id":true}`, `{"i_d":true}`, `{"id":false}`, `{"id":null}`, `{}`,
		`{"id":1}`, `{"id":1.5}`, `{"id":0.5}`, `{"id":-0.5}`, `{"id":1e3}`, `{"id":1e400}`,
		`{"id":"1.5"}`, `{"id":"0x10"}`, `{"id":"+5"}`, `{"id":" 5 "}`, `{"id":"1_000"}`,
		`{"id":"Infinity"}`, `{"id":"NaN"}`, `{"id":"true"}`, `{"id":"abc"}`, `{"id":"00"}`,
		`{"id":-1}`, `{"id":[1]}`, `{"id":[]}`, `{"id":{"id":3}}`, `{"id":9223372036854775808}`,
		// GoFrame 只去掉 ASCII 符号，非 ASCII 的空白、软连字符、全角字母都保留，这些写法不会绑定到 id。
		`{"i­d":5}`, `{"i d":5}`, `{"ｉd":5}`, `{"ıd":5}`, `{"I-d":5}`,
	}
	for _, body := range jsonBodies {
		assertRecordIDMatchesBinding(t, client, baseURL, "application/json", body)
	}
	formBodies := []string{"id=true", "id=1.5", "id=0x10", "id[]=3", "id=%205", "id=0&id=7", "id=7&id=0"}
	for _, body := range formBodies {
		assertRecordIDMatchesBinding(t, client, baseURL, "application/x-www-form-urlencoded", body)
	}
}

func serveRecordIDBinding(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindHandler("POST:/record-id", func(r *ghttp.Request) {
		var req recordIDBindingReq
		if parseErr := r.Parse(&req); parseErr != nil {
			r.Response.Write("parse error: ", parseErr.Error())
			return
		}
		r.Response.Write(fmt.Sprintf("bound=%t carries=%t", req.Id > 0, isUpdatePermissionRequest(r)))
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d/record-id", server.GetListenedPort())
}

func assertRecordIDMatchesBinding(t *testing.T, client http.Client, url, contentType, body string) {
	t.Helper()
	response, err := client.Post(url, contentType, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var bound, carries bool
	if _, err = fmt.Sscanf(string(data), "bound=%t carries=%t", &bound, &carries); err != nil {
		t.Fatalf("%s body %s: unexpected response %q", contentType, body, data)
	}
	if bound != carries {
		t.Fatalf("%s body %s: bound id > 0 is %v but permission treats it as editing = %v", contentType, body, bound, carries)
	}
}

var deletedPermissionCodePattern = regexp.MustCompile(`^(.+):deleted:(list|restore|purge)$`)

// 接口要求的权限码必须在初始化 SQL 里有对应的菜单或按钮，否则除平台超级管理员外无法授予任何角色。
// 回收站权限由初始化 SQL 按资源批量生成，只要资源已登记即可。
func TestRoutePermissionCodesAreSeeded(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "manifest", "sql", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("read init sql: %v", err)
	}
	var sql strings.Builder
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		sql.Write(content)
	}
	seeded := sql.String()
	permissionRulesMu.RLock()
	defer permissionRulesMu.RUnlock()
	for route, rule := range permissionRules {
		for _, code := range append(append([]string{}, rule.codes...), rule.createCode, rule.updateCode) {
			if code == "" || strings.Contains(seeded, "'"+code+"'") {
				continue
			}
			if match := deletedPermissionCodePattern.FindStringSubmatch(code); match != nil && strings.Contains(seeded, "('"+match[1]+"',") {
				continue
			}
			t.Errorf("%s requires %s, which has no seeded menu or button", route, code)
		}
	}
}

// 强制改密页面要先读取个人资料判断是否由企业目录管理密码，这个只读接口不能被强制改密拦截。
func TestForcePasswordChangeAllowsReadingOwnProfile(t *testing.T) {
	if !isForcePasswordChangeExemptRoute("GET", "/admin/user/profile") {
		t.Fatal("GET /admin/user/profile must stay reachable while a password change is required")
	}
}

// 会话版本过期的旧请求只清理自己的在线标记，不能把同账号重新登录的新会话一起踢掉。
func TestStaleSessionVersionRemovesOnlyItsOwnMarker(t *testing.T) {
	source, err := os.ReadFile("permission.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	start := strings.Index(text, "if !systemsession.SessionVersionsMatch(")
	if start < 0 {
		t.Fatal("AccountGuard session version check not found")
	}
	branch := text[start : start+strings.Index(text[start:], "return\n\t}")]
	if strings.Contains(branch, "CleanupSession(") || !strings.Contains(branch, "RemoveStaleSession(") {
		t.Fatalf("a stale session must remove only its own marker:\n%s", branch)
	}
}

func TestJobCenterPermissionMatrix(t *testing.T) {
	cases := []struct {
		method string
		path   string
		codes  []string
	}{
		{http.MethodGet, "/admin/job-center/overview", []string{"job-center:overview:view"}},
		{http.MethodGet, "/admin/job-center/agent-configurations", []string{"job-center:configuration:list"}},
		{http.MethodPost, "/admin/job-center/agent-configurations/save", []string{"job-center:configuration:manage"}},
		{http.MethodGet, "/admin/agent-manager/environments", []string{"agent-manager:environment:list"}},
		{http.MethodGet, "/admin/agent-manager/nodes", []string{"agent-manager:node:list", "agent-manager:diagnostic:list"}},
		{http.MethodPost, "/admin/agent-manager/nodes/delete", []string{"agent-manager:node:delete"}},
		{http.MethodGet, "/admin/agent-manager/configurations", []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:configuration:package"}},
		{http.MethodPost, "/admin/agent-manager/configurations/package", []string{"agent-manager:configuration:package"}},
		{http.MethodPost, "/admin/agent-manager/nodes/approve", []string{"agent-manager:node:approve"}},
		{http.MethodGet, "/admin/agent-manager/certificate-authorities", []string{"agent-manager:configuration:list", "agent-manager:configuration:manage", "agent-manager:ca:manage"}},
		{http.MethodGet, "/admin/agent-manager/diagnostics", []string{"agent-manager:diagnostic:list"}},
		{http.MethodGet, "/admin/job-center/jobs", []string{"job-center:job:list"}},
		{http.MethodGet, "/admin/job-center/jobs/detail", []string{"job-center:job:edit"}},
		{http.MethodPost, "/admin/job-center/jobs/trigger", []string{"job-center:job:trigger"}},
		{http.MethodGet, "/admin/job-center/executions", []string{"job-center:execution:list"}},
		{http.MethodGet, "/admin/job-center/executions/shard-attempts", []string{"job-center:execution:list"}},
		{http.MethodPost, "/admin/job-center/executions/cancel", []string{"job-center:execution:cancel"}},
		{http.MethodGet, "/admin/job-center/alert-rules", []string{"job-center:alert:list"}},
		{http.MethodPost, "/admin/job-center/alert-rules/save", []string{"job-center:alert:manage"}},
		{http.MethodGet, "/admin/job-center/alert-events", []string{"job-center:alert:list"}},
		{http.MethodPost, "/admin/job-center/alert-events/retry", []string{"job-center:alert:manage"}},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
			if !ok {
				t.Fatalf("permission rule is missing")
			}
			if len(codes) != len(tc.codes) {
				t.Fatalf("unexpected codes: %#v", codes)
			}
			for index := range tc.codes {
				if codes[index] != tc.codes[index] {
					t.Fatalf("unexpected codes: %#v", codes)
				}
			}
		})
	}
}

func TestJobOptionsAllowAnyConsumerListPermission(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/job-center/jobs/options", false)
	if !ok {
		t.Fatal("job options permission rule is missing")
	}
	want := []string{"job-center:job:list", "job-center:execution:list", "job-center:alert:list"}
	if len(codes) != len(want) {
		t.Fatalf("job options permissions = %#v", codes)
	}
	for index := range want {
		if codes[index] != want[index] {
			t.Fatalf("job options permissions = %#v", codes)
		}
	}
}

func TestRuntimeEnvironmentOptionsAllowEveryPageConsumer(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/agent-manager/environments/options", false)
	if !ok {
		t.Fatal("runtime environment options permission rule is missing")
	}
	for _, expected := range []string{
		"agent-manager:environment:list", "agent-manager:node:list",
		"agent-manager:configuration:list", "agent-manager:configuration:manage",
		"agent-manager:configuration:package", "agent-manager:ca:manage", "agent-manager:diagnostic:list",
	} {
		found := false
		for _, code := range codes {
			if code == expected {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("runtime environment options permissions missing %q: %#v", expected, codes)
		}
	}
}

func TestTaskEnvironmentOptionsAllowConfigurationAndJobConsumers(t *testing.T) {
	codes, ok := permissionCodesForRoute(http.MethodGet, "/admin/job-center/environments/options", false)
	if !ok {
		t.Fatal("Task environment options permission rule is missing")
	}
	for _, expected := range []string{
		"job-center:configuration:list", "job-center:job:list", "job-center:job:add", "job-center:job:edit",
	} {
		found := false
		for _, code := range codes {
			found = found || code == expected
		}
		if !found {
			t.Fatalf("Task environment options permissions missing %q: %#v", expected, codes)
		}
	}
}

func TestJobCenterIsTenantScopedInsteadOfPlatformOnly(t *testing.T) {
	if isPlatformControlPath("/admin/job-center/jobs") {
		t.Fatal("job center must be available to authorized ordinary tenants")
	}
	if !canAccessPlatformControlPath("tenant_a", "/admin/job-center/jobs") {
		t.Fatal("ordinary tenants must be allowed through the platform path gate")
	}
}

// 数据导出的三个接口各自校验对应权限码：查看列表、创建导出、下载文件。
func TestDataExportRoutesRequireTheirPermissionCodes(t *testing.T) {
	cases := []struct {
		method, path string
		want         []string
	}{
		{http.MethodGet, "/api/v1/admin/data-export/list", []string{"system:data-export:list"}},
		{http.MethodPost, "/api/v1/admin/data-export/create", []string{"system:data-export:create"}},
		{http.MethodGet, "/api/v1/admin/data-export/download", []string{"system:data-export:download"}},
	}
	for _, tc := range cases {
		codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
		if !ok || !reflect.DeepEqual(codes, tc.want) {
			t.Fatalf("%s %s codes=%v ok=%v, want %v", tc.method, tc.path, codes, ok, tc.want)
		}
		if isPermissionExemptRoute(tc.method, tc.path) {
			t.Fatalf("%s %s must not skip the permission check", tc.method, tc.path)
		}
	}
}

// 已过期、宽限期的租户只读，但仍能创建数据导出把自己的数据带走；下载是 GET，本来就不受只读限制。
func TestReadOnlyTenantsCanStillCreateDataExports(t *testing.T) {
	for _, path := range []string{"/api/v1/admin/data-export/create", "/admin/data-export/create/"} {
		if !allowedWhileReadOnly(http.MethodPost, path) {
			t.Fatalf("POST %s must be allowed while the tenant is read-only", path)
		}
	}
	if allowedWhileReadOnly(http.MethodPut, "/api/v1/admin/data-export/create") {
		t.Fatal("only POST create is whitelisted while read-only")
	}
}

func TestDeletedDataRoutePermissionCatalogMatchesResources(t *testing.T) {
	for _, test := range []struct{ method, path, action string }{
		{"GET", "/admin/deleted-data/list", "list"},
		{"POST", "/admin/deleted-data/preview", "list"},
		{"POST", "/admin/deleted-data/restore", "restore"},
		{"POST", "/admin/deleted-data/purge", "purge"},
	} {
		got, found := permissionCodesForRoute(test.method, test.path, false)
		if !found {
			t.Fatalf("missing permission rule for %s", test.path)
		}
		got = append([]string(nil), got...)
		want := recyclecatalog.DeletedDataPermissionCodes(test.action)
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s route permissions differ from registered resources", test.path)
		}
	}
}

func TestDeletedDataAuditingCannotBeDisabledByOptionalModules(t *testing.T) {
	if !isOperationLogModuleEnabled(context.Background(), "deleted-data") {
		t.Fatal("permission recovery and permanent deletion must be audited")
	}
}

func TestDeletedDataMutationCommitsBeforeSessionCacheCleanup(t *testing.T) {
	for _, request := range []any{system.DeletedDataRestoreReq{}, system.DeletedDataPurgeReq{}} {
		meta, ok := reflect.TypeOf(request).FieldByName("Meta")
		if !ok || meta.Tag.Get("transaction") != "service" {
			t.Fatalf("%T must own its tenant transaction so session cleanup follows commit", request)
		}
	}
}

// 我的套餐的四个接口各自校验对应权限码：查看、申请续费、取消续费订单。
func TestSubscriptionRoutesRequireTheirPermissionCodes(t *testing.T) {
	cases := []struct {
		method, path string
		want         []string
	}{
		{http.MethodGet, "/api/v1/admin/subscription/overview", []string{"system:subscription:view"}},
		{http.MethodGet, "/api/v1/admin/subscription/order/list", []string{"system:subscription:view"}},
		{http.MethodPost, "/api/v1/admin/subscription/renew", []string{"system:subscription:renew"}},
		{http.MethodPost, "/api/v1/admin/subscription/order/cancel", []string{"system:subscription:cancel"}},
	}
	for _, tc := range cases {
		codes, ok := permissionCodesForRoute(tc.method, tc.path, false)
		if !ok || !reflect.DeepEqual(codes, tc.want) {
			t.Fatalf("%s %s codes=%v ok=%v, want %v", tc.method, tc.path, codes, ok, tc.want)
		}
		if isPermissionExemptRoute(tc.method, tc.path) {
			t.Fatalf("%s %s must not skip the permission check", tc.method, tc.path)
		}
	}
}

// 已过期、宽限期的租户只读，但必须能申请续费和取消自己的续费申请，其他写操作仍然拒绝。
func TestReadOnlyTenantsCanStillRequestRenewal(t *testing.T) {
	for _, path := range []string{"/api/v1/admin/subscription/renew", "/api/v1/admin/subscription/order/cancel", "/admin/subscription/renew/"} {
		if !allowedWhileReadOnly(http.MethodPost, path) {
			t.Fatalf("POST %s must be allowed while the tenant is read-only", path)
		}
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/admin/user/edit"},
		{http.MethodPost, "/api/v1/admin/platform/commerce/order/create"},
		{http.MethodPut, "/api/v1/admin/subscription/renew"},
	} {
		if allowedWhileReadOnly(route.method, route.path) {
			t.Fatalf("%s %s must stay blocked while the tenant is read-only", route.method, route.path)
		}
	}
}
