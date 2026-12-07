package configenv

import (
	"context"
	"os"
	"regexp"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gcfg"
)

const testConfig = `
database:
  default:
    host: "127.0.0.1"
    user: "vogo_app"
    pass: "file-password"
  ddl:
    user: "vogo_ddl"
    pass: "file-ddl-password"
redis:
  default:
    address: "127.0.0.1:6379"
    pass: "file-redis-password"
jwt:
  accessSecret: "file-access-secret"
server:
  address: ":8888"
`

func newTestAdapter(t *testing.T, env map[string]string) *Adapter {
	t.Helper()
	base, err := gcfg.NewAdapterContent(testConfig)
	if err != nil {
		t.Fatal(err)
	}
	return NewAdapter(base, func(name string) (string, bool) {
		value, ok := env[name]
		return value, ok
	})
}

func TestEnvironmentValueReplacesTheConfiguredSecret(t *testing.T) {
	adapter := newTestAdapter(t, map[string]string{"VOGO_JWT_ACCESS_SECRET": "env-access-secret"})

	value, err := adapter.Get(context.Background(), "jwt.accessSecret")

	if err != nil || value != "env-access-secret" {
		t.Fatalf("jwt.accessSecret = %v, %v; want the environment value", value, err)
	}
}

// GoFrame 取数据库和 Redis 配置时读的是整个节点（database、redis），覆盖值必须出现在节点里，其余字段保持文件里的值。
func TestEnvironmentValueAppearsWhenAParentNodeIsRead(t *testing.T) {
	adapter := newTestAdapter(t, map[string]string{"VOGO_DB_PASSWORD": "env-password", "VOGO_REDIS_PASSWORD": "env-redis"})
	ctx := context.Background()

	database, err := adapter.Get(ctx, "database")
	if err != nil {
		t.Fatal(err)
	}
	node := gjson.New(database)
	if node.Get("default.pass").String() != "env-password" || node.Get("default.user").String() != "vogo_app" {
		t.Fatalf("database node = %v; want the environment password and the file user", database)
	}
	if node.Get("ddl.pass").String() != "file-ddl-password" {
		t.Fatalf("database.ddl.pass must keep the file value when its variable is unset, got %v", node.Get("ddl.pass"))
	}

	data, err := adapter.Data(ctx)
	if err != nil {
		t.Fatal(err)
	}
	all := gjson.New(data)
	if all.Get("redis.default.pass").String() != "env-redis" || all.Get("redis.default.address").String() != "127.0.0.1:6379" {
		t.Fatalf("Data() = %v; want the environment Redis password and the file address", data)
	}
}

// 覆盖只改返回给调用方的副本；文件适配器缓存的配置不能被改掉，否则以后读到的就不是文件内容。
func TestEnvironmentOverrideDoesNotChangeTheUnderlyingConfig(t *testing.T) {
	base, err := gcfg.NewAdapterContent(testConfig)
	if err != nil {
		t.Fatal(err)
	}
	adapter := NewAdapter(base, func(name string) (string, bool) {
		return "env-password", name == "VOGO_DB_PASSWORD"
	})
	ctx := context.Background()
	if _, err = adapter.Data(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = adapter.Get(ctx, "database.default"); err != nil {
		t.Fatal(err)
	}

	original, err := base.Get(ctx, "database.default.pass")
	if err != nil || original != "file-password" {
		t.Fatalf("underlying database.default.pass = %v, %v; want it unchanged", original, err)
	}
}

// docker compose 写 ${VOGO_DB_PASSWORD:-} 时未设置的变量是空串；空串不能把文件里的值覆盖成空。
func TestEmptyEnvironmentValueKeepsTheFileValue(t *testing.T) {
	adapter := newTestAdapter(t, map[string]string{"VOGO_DB_PASSWORD": "  "})

	value, err := adapter.Get(context.Background(), "database.default.pass")

	if err != nil || value != "file-password" {
		t.Fatalf("database.default.pass = %v, %v; want the file value", value, err)
	}
	if len(adapter.OverriddenKeys()) != 0 {
		t.Fatalf("an empty variable must not count as an override, got %v", adapter.OverriddenKeys())
	}
}

func TestOverriddenKeysListsConfigKeysWithoutValues(t *testing.T) {
	adapter := newTestAdapter(t, map[string]string{"VOGO_REDIS_PASSWORD": "env-redis", "VOGO_JWT_ACCESS_SECRET": "env-access"})

	keys := adapter.OverriddenKeys()

	if len(keys) != 2 || keys[0] != "jwt.accessSecret" || keys[1] != "redis.default.pass" {
		t.Fatalf("OverriddenKeys() = %v; want the two config keys in table order", keys)
	}
}

func TestUnrelatedConfigIsReadFromTheFile(t *testing.T) {
	adapter := newTestAdapter(t, map[string]string{"VOGO_JWT_ACCESS_SECRET": "env-access"})

	value, err := adapter.Get(context.Background(), "server.address")

	if err != nil || value != ":8888" {
		t.Fatalf("server.address = %v, %v; want the file value", value, err)
	}
}

// 表里的每个配置项都要真实存在于仓库配置文件，变量名统一用 VOGO_ 前缀且不重复；写错键名时覆盖会悄悄不生效。
func TestEverySecretBindingMatchesTheRepositoryConfig(t *testing.T) {
	raw, err := os.ReadFile("../../../manifest/config/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	config, err := gjson.LoadContent(raw)
	if err != nil {
		t.Fatal(err)
	}
	envName := regexp.MustCompile(`^VOGO_[A-Z0-9_]+$`)
	seenEnv := map[string]bool{}
	seenKey := map[string]bool{}
	for _, binding := range SecretBindings() {
		if !envName.MatchString(binding.Env) || seenEnv[binding.Env] || seenKey[binding.Key] {
			t.Fatalf("binding %+v must use a unique VOGO_ variable and a unique key", binding)
		}
		seenEnv[binding.Env] = true
		seenKey[binding.Key] = true
		if config.Get(binding.Key).IsNil() {
			t.Fatalf("%s is not in manifest/config/config.yaml", binding.Key)
		}
	}
}
