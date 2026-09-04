package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestApiRoutePrefixesUseVersionedNamespace(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		t.Assert(strings.Contains(text, `s.Group("/api/v1"`), true)
		t.Assert(strings.Contains(text, `group.Group("/admin"`), true)
		t.Assert(strings.Contains(text, `s.Group("/admin"`), false)
		t.Assert(strings.Contains(text, `s.Group("/portal"`), false)
		t.Assert(strings.Contains(text, `s.Group("/common"`), false)
	})
}

func TestPlatformControlRoutesAreMountedOnlyOnce(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		t.Assert(strings.Count(text, `group.Bind(admin.Gen.SchemaList)`), 1)
		t.Assert(strings.Count(text, `group.Bind(admin.TenantPackage.List)`), 1)
		t.Assert(strings.Count(text, `group.Bind(admin.Tenant.List)`), 1)
		t.Assert(strings.Contains(text, `旧 /tenant 和 /gen 暂保留兼容`), false)
	})
}

func TestFrontendStaticResourceDirectoriesExist(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		portalRoot := filepath.Join("..", "..", "resource", "public", "portal")
		adminRoot := filepath.Join("..", "..", "resource", "public", "admin")

		portalStat, err := os.Stat(portalRoot)
		t.AssertNil(err)
		t.Assert(portalStat.IsDir(), true)

		adminStat, err := os.Stat(adminRoot)
		t.AssertNil(err)
		t.Assert(adminStat.IsDir(), true)
	})
}

func TestFrontendStaticRoutesUseSchemeBLayout(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		t.Assert(strings.Contains(text, `s.SetServerRoot("resource/public/portal")`), true)
		t.Assert(strings.Contains(text, `s.AddStaticPath("/admin", "resource/public/admin")`), true)
		t.Assert(strings.Contains(text, `strings.HasPrefix(path, "/api/")`), true)
	})
}

func TestCronLogsUseCronRoutesAndSystemStatusKeepsOnlyStatusFeatures(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		t.Assert(strings.Contains(text, `group.Group("/ops"`), false)
		t.Assert(strings.Contains(text, `group.Group("/monitor"`), true)
		t.Assert(strings.Contains(text, `group.Group("/system"`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.Ops.Overview)`), false)
		t.Assert(strings.Contains(text, `group.Bind(admin.Ops.Health)`), false)
		t.Assert(strings.Contains(text, `group.Bind(admin.Ops.`), false)
		t.Assert(strings.Contains(text, `group.Bind(admin.Cron.LogList)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.Cron.LogDetail)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.Cron.LogRetry)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.Cron.LogClear)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.SystemStatus.CronLog`), false)
		t.Assert(strings.Contains(text, `group.Bind(admin.SystemStatus.MigrationList)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.SystemStatus.Storage)`), true)
	})
}

func TestAccountLockingIsPartOfUserManagement(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		t.Assert(strings.Contains(text, `group.Bind(admin.User.Unlock)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.User.Lock)`), true)
		t.Assert(strings.Contains(text, `group.Group("/account-lock"`), false)
		t.Assert(strings.Contains(text, `admin.AccountLock`), false)
	})
}

func TestLogoutRouteIsMountedBeforeAdminAuth(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		logoutIndex := strings.Index(text, `group.Bind(admin.Auth.Logout)`)
		adminAuthIndex := strings.Index(text, `group.Middleware(middleware.AdminAuth)`)
		t.AssertNE(logoutIndex, -1)
		t.AssertNE(adminAuthIndex, -1)
		t.AssertLT(logoutIndex, adminAuthIndex)
	})
}
