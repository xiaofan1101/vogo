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

func TestSystemStatusRoutesUseSystemNaming(t *testing.T) {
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
		t.Assert(strings.Contains(text, `group.Bind(admin.SystemStatus.CronLogList)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.SystemStatus.MigrationList)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.SystemStatus.Storage)`), true)
	})
}

func TestPublicDataIntegrationIngestRouteUsesDataIntegrationNamespace(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		t.Assert(strings.Contains(text, `group.Group("/data-integration"`), true)
		t.Assert(strings.Contains(text, `group.Bind(dataIntegrationController.DataIntegration.Ingest)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.Rule.Ingest)`), false)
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

func TestDataIntegrationAgentWebSocketRouteIsMountedBeforeAdminAuth(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		wsIndex := strings.Index(text, `group.GET("/data-integration/agent/ws", service.DataIntegrationAgent().ServeWebSocket)`)
		adminAuthIndex := strings.Index(text, `group.Middleware(middleware.AdminAuth)`)
		t.AssertNE(wsIndex, -1)
		t.AssertNE(adminAuthIndex, -1)
		t.AssertLT(wsIndex, adminAuthIndex)
	})
}

func TestDataIntegrationRoutesAreSeparatedFromStrategyEngine(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source, err := os.ReadFile("cmd.go")
		t.AssertNil(err)
		text := string(source)

		t.Assert(strings.Contains(text, `group.Group("/data-integration"`), true)
		t.Assert(strings.Contains(text, `group.Group("/data")`), false)
		t.Assert(strings.Contains(text, `group.Group("/strategy"`), true)
		t.Assert(strings.Contains(text, `group.Group("/rule"`), false)
		t.Assert(strings.Contains(text, `group.Bind(strategyController.Strategy.SetList)`), true)
		t.Assert(strings.Contains(text, `group.Bind(admin.Rule.`), false)
		t.Assert(strings.Contains(text, `group.GET("/rule-agent/ws"`), false)
		t.Assert(strings.Contains(text, `group.GET("/data-agent/ws"`), false)
	})
}
