package cmd

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"
)

const releaseFixture = `system: {mode: product}
database:
  default: {type: pgsql, host: db.example.org, user: app, pass: fixture-db-password, name: vogo_deleted_test_config}
redis:
  default: {address: 'cache.example.org:6379', pass: fixture-cache-password}
jwt:
  accessSecret: fixture-access-key-for-tests-only-0123456789
  memberAccessSecret: fixture-member-key-for-tests-only-9876543210
`

func loadReleaseFixture(t *testing.T, content string) error {
	t.Helper()
	previous, mode := g.Cfg().GetAdapter(), gmode.Mode()
	db := maps.Clone(gdb.GetAllConfig())
	t.Cleanup(func() {
		g.Cfg().SetAdapter(previous)
		gmode.Set(mode)
		if err := gdb.SetConfig(db); err != nil {
			t.Fatal(err)
		}
	})
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o400); err != nil {
		t.Fatal(err)
	}
	return loadReleaseConfig(context.Background(), path)
}

func TestReleaseConfigRequiresProtectedFileAndProductionCredentials(t *testing.T) {
	const marker = "fixture-sensitive-marker"
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := loadReleaseConfig(context.Background(), path); err == nil {
		t.Fatal("缺配置时禁止继续启动")
	}
	if err := os.WriteFile(path, []byte(releaseFixture), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := loadReleaseConfig(context.Background(), path); err == nil {
			t.Fatal("禁止从所有用户可读的文件加载凭据")
		}
	}
	for name, content := range map[string]string{
		"empty":                  "",
		"malformed":              "jwt: [" + marker,
		"multiple documents":     releaseFixture + "---\nsecret: " + marker,
		"development":            strings.Replace(releaseFixture, "product", "develop", 1),
		"invalid mode":           strings.Replace(releaseFixture, "product", marker, 1),
		"ddl":                    strings.Replace(releaseFixture, "database:", "database:\n  ddl: {pass: "+marker+"}", 1),
		"missing db credential":  strings.Replace(releaseFixture, "fixture-db-password", "''", 1),
		"redis default password": strings.Replace(releaseFixture, "fixture-cache-password", "'123456'", 1),
		"invalid signing key":    strings.Replace(releaseFixture, "fixture-access-key-for-tests-only-0123456789", marker, 1),
		"duplicate signing key":  strings.Replace(releaseFixture, "fixture-member-key-for-tests-only-9876543210", "fixture-access-key-for-tests-only-0123456789", 1),
		"invalid redis tls":      strings.Replace(releaseFixture, "address:", "tls: "+marker+", address:", 1),
		"skip peer verification": strings.Replace(releaseFixture, "address:", "tlsSkipVerify: true, address:", 1),
		"invalid pg tls":         strings.Replace(releaseFixture, "type:", "extra: 'sslmode="+marker+"', type:", 1),
		"ambiguous pg tls":       strings.Replace(releaseFixture, "type:", "extra: 'sslmode=disable&sslmode=require', type:", 1),
	} {
		t.Run(name, func(t *testing.T) {
			err := loadReleaseFixture(t, content)
			if err == nil || strings.Contains(fmt.Sprintf("%+v", err), "fixture-") {
				t.Fatal("配置应被拒绝，且错误和堆栈不得回显配置值")
			}
		})
	}
}

func TestReleaseConfigTransportDefaultsAndOverrides(t *testing.T) {
	for _, tt := range []struct {
		name, extra, redis string
		wantExtra          string
		wantTLS            bool
	}{
		{"defaults", "", "", "sslmode=verify-full", true},
		{"keep other driver options", "connect_timeout=10", "tls: true, ", "connect_timeout=10&sslmode=verify-full", true},
		{"disable postgres only", "sslmode=disable", "", "sslmode=disable", true},
		{"disable redis only", "", "tls: false, ", "sslmode=verify-full", false},
		{"disable both", "sslmode=disable", "tls: false, ", "sslmode=disable", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			content := strings.Replace(releaseFixture, "address:", tt.redis+"address:", 1)
			if tt.extra != "" {
				content = strings.Replace(content, "type:", "extra: '"+tt.extra+"', type:", 1)
			}
			if err := loadReleaseFixture(t, content); err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			nodes, err := gdb.GetConfigGroup(gdb.DefaultGroupName)
			if err != nil || len(nodes) != 1 || nodes[0].Extra != tt.wantExtra {
				t.Fatal("实际 PostgreSQL 连接配置不符合预期")
			}
			redis, err := gredis.ConfigFromMap(g.Cfg().MustGet(ctx, "redis.default").Map())
			if err != nil || redis.TLS != tt.wantTLS || redis.TLSSkipVerify {
				t.Fatal("实际 Redis 连接配置不符合预期")
			}
		})
	}
}

// GoFrame 允许多节点及 link。每个节点独立保留连接参数，不能让 link 重读时丢失 TLS 默认值。
func TestReleaseDatabaseAppliesTLSAfterLinkParsing(t *testing.T) {
	content := strings.Replace(releaseFixture,
		"default: {type: pgsql, host: db.example.org, user: app, pass: fixture-db-password, name: vogo_deleted_test_config}",
		`default:
    - link: "pgsql:app:fixture-password@tcp(127.0.0.1:1)/vogo_deleted_test_config?connect_timeout=10"
    - link: "pgsql:app:fixture-password@tcp(127.0.0.1:1)/vogo_deleted_test_config?sslmode=disable"`, 1)
	if err := loadReleaseFixture(t, content); err != nil {
		t.Fatal(err)
	}
	group, err := gdb.GetConfigGroup(gdb.DefaultGroupName)
	if err != nil || len(group) != 2 || group[0].Extra != "connect_timeout=10&sslmode=verify-full" || group[1].Extra != "sslmode=disable" {
		t.Fatal("多节点连接参数不符合预期")
	}
}

func TestProductionDatabaseRefusesAmbiguousConnectionOptions(t *testing.T) {
	for _, extra := range []string{"user=fixture-user", "password=fixture-pass", "host=other", "hostaddr=127.0.0.2", "port=6543", "dbname=other",
		"application_name=worker%20user%3Dother", "options=-crole%3Dother", "sslmode=disable&sslmode=require", "sslmode%5B0%5D=disable"} {
		for _, node := range []string{
			"{type: pgsql, host: db.example.org, user: app, pass: fixture-db-password, name: vogo_deleted_test_config, extra: '" + extra + "'}",
			"{link: 'pgsql:app:fixture-db-password@tcp(localhost:5432)/vogo_deleted_test_config?" + extra + "'}",
		} {
			content := strings.Replace(releaseFixture, "{type: pgsql, host: db.example.org, user: app, pass: fixture-db-password, name: vogo_deleted_test_config}", node, 1)
			if err := loadReleaseFixture(t, content); err == nil || strings.Contains(fmt.Sprintf("%+v", err), "fixture-") {
				t.Errorf("ambiguous option %q must fail without echoing connection values", strings.Split(extra, "=")[0])
			}
		}
	}
}
