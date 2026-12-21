package apisweep

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"golang.org/x/crypto/bcrypt"

	"vogo/internal/cmd"
	"vogo/internal/library/datadir"
	"vogo/internal/test/ldapfixture"
	"vogo/internal/test/pgtest"
	"vogo/internal/test/pgtest/pgdsn"
)

const (
	testDataSQL        = "../../../manifest/sql/test-data.sql"
	testDataCleanupSQL = "../../../manifest/sql/test-data-cleanup.sql"
	// testTenant 和 testTenantHost 是测试数据里的测试租户和它绑定的域名，platformHost 访问的是平台租户。
	testTenant     = "vogo_test"
	testTenantHost = "vogo-test.localhost"
	platformHost   = "localhost"
	platformTenant = "default"
	// 测试数据里的固定编号：平台管理员（初始化种子）、测试租户管理员、测试租户的第一个会员。
	platformAdminID = 1
	tenantAdminID   = int64(9000000000106000001)
	testMemberID    = int64(9000000000201000001)
)

// sweepConfig 是巡检进程的配置：按 SaaS 模式按域名识别租户，签发令牌用只在测试里用的密钥；Agent 安装包模板
// 从临时目录读（见 writeAgentTemplate）。
func sweepConfig(agentTemplateDir string) (string, error) {
	raw, err := json.Marshal(map[string]any{
		"system": map[string]any{"mode": "develop"},
		"tenant": map[string]any{"mode": "saas"},
		"jwt": map[string]any{"accessSecret": "apisweep-access-secret-0123456789abcdef",
			"memberAccessSecret": "apisweep-member-secret-0123456789abcdef"},
		"agentManager": map[string]any{"packaging": map[string]any{"templateDir": agentTemplateDir}},
	})
	return string(raw), err
}

// agentTemplateName 是 Linux amd64 的 Task Agent 安装包模板文件名。正式环境的模板在发布构建时生成，测试里放一个
// 占位文件：下载安装包只在模板后面追加租户的接入信息，不解析模板内容。
const agentTemplateName = "vogo-agent-task-linux-amd64"

// errOutboundBlocked 拒绝没有本地模拟服务接管的 HTTPS 请求。
var errOutboundBlocked = errors.New("apisweep: outbound network is blocked")

// env 是一轮巡检的环境：起在本进程里的 Server、超级用户连接和三种身份。
type env struct {
	ldap      *ldapfixture.Server
	providers *sweepProviders
	db        *sql.DB
	client    *client
	platform  identity // 平台租户的超级管理员
	tenant    identity // 测试租户的管理员
	member    identity // 测试租户的会员
	tenantAn  identity // 测试租户域名下的匿名访问
	anon      identity // 平台域名下的匿名访问
}

func setupEnv(t *testing.T) *env {
	t.Helper()
	pgtest.RequireDB(t)
	useSweepConfig(t, writeAgentTemplate(t))
	blockOutboundDNS(t)
	datadir.UseRootForTest(t.TempDir())
	db, err := pgdsn.Open(t.Context(), os.Getenv(pgtest.PostgresDSNEnv), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &env{db: db, providers: newSweepProviders(t), ldap: ldapfixture.Start(t)}
	e.loadTestData(t)
	e.client = startServer(t)
	e.anon = identity{name: "匿名（平台）", host: platformHost}
	e.tenantAn = identity{name: "匿名（测试租户）", host: testTenantHost}
	return e
}

func useSweepConfig(t *testing.T, agentTemplateDir string) {
	content, err := sweepConfig(agentTemplateDir)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := gcfg.NewAdapterContent(content)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// writeAgentTemplate 在临时目录放一个 Agent 安装包模板，返回目录。
func writeAgentTemplate(t *testing.T) string {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, agentTemplateName), []byte("apisweep-agent-template"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// 解析器只认本地主机和巡检接管的域名，所有其他域名返回 NXDOMAIN。
func blockOutboundDNS(t *testing.T) {
	previous := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: sweepDNS}
	t.Cleanup(func() { net.DefaultResolver = previous })
}

// loadTestData 装入手工测试数据（两个租户、各模块都有数据），给三个登录账号设上巡检密码；结束时清掉。
// 上次巡检中途退出留下了测试租户时先清理再装。
func (e *env) loadTestData(t *testing.T) {
	t.Helper()
	var exists bool
	if err := e.db.QueryRow("SELECT EXISTS (SELECT 1 FROM public.tenant WHERE id = $1)", testTenant).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		e.execFile(t, testDataCleanupSQL)
	}
	var platformPassword string
	var mustChange bool
	if err := e.db.QueryRow("SELECT password, must_change_password FROM shared.admin_user WHERE tenant_id = $1 AND id = $2",
		platformTenant, platformAdminID).Scan(&platformPassword, &mustChange); err != nil {
		t.Fatal(err)
	}
	e.execFile(t, testDataSQL)
	t.Cleanup(func() {
		e.execFile(t, testDataCleanupSQL)
		e.exec(t, "UPDATE shared.admin_user SET password = $3, must_change_password = $4 WHERE tenant_id = $1 AND id = $2",
			platformTenant, platformAdminID, platformPassword, mustChange)
	})
	hash, err := bcrypt.GenerateFromPassword([]byte(sweepPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	e.exec(t, "UPDATE shared.admin_user SET password = $3, must_change_password = false WHERE tenant_id = $1 AND id = $2",
		platformTenant, platformAdminID, string(hash))
	e.exec(t, "UPDATE shared.admin_user SET password = $3, must_change_password = false WHERE tenant_id = $1 AND id = $2",
		testTenant, tenantAdminID, string(hash))
	e.exec(t, "UPDATE shared.tenant_member SET password = $3 WHERE tenant_id = $1 AND id = $2", testTenant, testMemberID, string(hash))
}

func (e *env) execFile(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.db.Exec(string(raw)); err != nil {
		t.Fatalf("执行 %s：%v", path, err)
	}
}

func (e *env) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.db.Exec(query, args...); err != nil {
		t.Fatalf("%s：%v", query, err)
	}
}

// startServer 按 Server 的启动顺序起 HTTP 服务（cmd.StartForTest：不启动后台任务和定时任务），让巡检通过本机 TLS 访问真实处理器。
func startServer(t *testing.T) *client {
	t.Helper()
	s, release, err := cmd.StartForTest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	if err = s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Shutdown() })
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(s.GetHandler()))
	t.Cleanup(tlsServer.Close)
	return newClient(tlsServer.URL, tlsServer.Client().Transport)
}
