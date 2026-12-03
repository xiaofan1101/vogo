// Package configenv 让部署环境用环境变量提供配置文件里的密钥和密码。
//
// 生产环境的配置文件只放地址、端口这类非敏感项；数据库密码、JWT 密钥、AES Key 等由环境变量注入，
// 不写进镜像，也不落在挂载的配置文件里。环境变量在进程启动时读取一次；变量未设置或为空白时沿用配置文件的值，
// 生产模式的启动检查仍会拒绝仓库默认值。
package configenv

import (
	"context"
	"os"
	"strings"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gcfg"
)

// SecretBinding 是一个配置项和提供它的环境变量。
type SecretBinding struct {
	Key string
	Env string
}

// secretBindings 列出可由环境变量覆盖的配置项。任务中心、Agent 中心、二次验证的根密钥和会员身份哈希密钥
// 一直只从各自的环境变量读取（VOGO_JOB_CENTER_AES_KEY、VOGO_AGENT_MANAGER_AES_KEY、VOGO_ACCOUNT_MFA_AES_KEY、
// VOGO_MEMBER_IDENTITY_HASH_KEY），不在此表。
var secretBindings = []SecretBinding{
	{Key: "jwt.accessSecret", Env: "VOGO_JWT_ACCESS_SECRET"},
	{Key: "jwt.memberAccessSecret", Env: "VOGO_JWT_MEMBER_ACCESS_SECRET"},
	{Key: "openApi.credentialSecret", Env: "VOGO_OPENAPI_CREDENTIAL_SECRET"},
	{Key: "payment.configAesKey", Env: "VOGO_PAYMENT_CONFIG_AES_KEY"},
	{Key: "configCenter.configAesKey", Env: "VOGO_CONFIG_CENTER_AES_KEY"},
	{Key: "database.default.pass", Env: "VOGO_DB_PASSWORD"},
	{Key: "database.ddl.pass", Env: "VOGO_DB_DDL_PASSWORD"},
	{Key: "database.admin.pass", Env: "VOGO_DB_ADMIN_PASSWORD"},
	{Key: "redis.default.pass", Env: "VOGO_REDIS_PASSWORD"},
	{Key: "jobCenter.alert.smtp.password", Env: "VOGO_SMTP_PASSWORD"},
	{Key: "sms.http.token", Env: "VOGO_SMS_HTTP_TOKEN"},
}

// SecretBindings 返回可由环境变量覆盖的配置项，供部署文档和测试核对。
func SecretBindings() []SecretBinding {
	return append([]SecretBinding(nil), secretBindings...)
}

type override struct {
	path  []string
	value string
}

// Adapter 包装原有的配置适配器，在读出的配置上叠加环境变量的值。
type Adapter struct {
	base      gcfg.Adapter
	overrides map[string]override
	keys      []string
}

// NewAdapter 用 lookup 读取环境变量（进程里传 os.LookupEnv），只读这一次。
func NewAdapter(base gcfg.Adapter, lookup func(string) (string, bool)) *Adapter {
	adapter := &Adapter{base: base, overrides: map[string]override{}}
	for _, binding := range secretBindings {
		value, ok := lookup(binding.Env)
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		adapter.overrides[binding.Key] = override{path: strings.Split(binding.Key, "."), value: value}
		adapter.keys = append(adapter.keys, binding.Key)
	}
	return adapter
}

// Install 把进程环境变量叠加到默认配置实例上，返回被覆盖的配置项名（不含值）。必须在读取任何配置之前调用。
func Install(config *gcfg.Config) []string {
	adapter := NewAdapter(config.GetAdapter(), os.LookupEnv)
	config.SetAdapter(adapter)
	return adapter.OverriddenKeys()
}

// OverriddenKeys 返回由环境变量提供的配置项名，按表中顺序排列。
func (a *Adapter) OverriddenKeys() []string {
	return append([]string(nil), a.keys...)
}

// Available 沿用原适配器的判断。
func (a *Adapter) Available(ctx context.Context, resource ...string) bool {
	return a.base.Available(ctx, resource...)
}

// Get 读取 pattern 对应的值；pattern 本身或它下面有被覆盖的配置项时，返回叠加后的副本。
func (a *Adapter) Get(ctx context.Context, pattern string) (any, error) {
	if item, ok := a.overrides[pattern]; ok {
		return item.value, nil
	}
	if !a.affects(pattern) {
		return a.base.Get(ctx, pattern)
	}
	data, err := a.Data(ctx)
	if err != nil {
		return nil, err
	}
	return gjson.New(data).Get(pattern).Val(), nil
}

// Data 返回全部配置，被覆盖的配置项换成环境变量的值。原适配器缓存的配置不会被修改。
func (a *Adapter) Data(ctx context.Context) (map[string]any, error) {
	data, err := a.base.Data(ctx)
	if err != nil || len(a.overrides) == 0 {
		return data, err
	}
	result := copyMap(data)
	for _, key := range a.keys {
		item := a.overrides[key]
		setPath(result, item.path, item.value)
	}
	return result, nil
}

// affects 判断读取 pattern 时是否会读到被覆盖的配置项，即 pattern 是整份配置或某个被覆盖项的上级节点。
func (a *Adapter) affects(pattern string) bool {
	if len(a.overrides) == 0 {
		return false
	}
	if pattern == "" || pattern == "." {
		return true
	}
	for key := range a.overrides {
		if strings.HasPrefix(key, pattern+".") {
			return true
		}
	}
	return false
}

// setPath 沿 path 逐层复制节点后写入 value，只复制经过的节点，其余节点与原配置共享。
func setPath(node map[string]any, path []string, value string) {
	for _, name := range path[:len(path)-1] {
		child, _ := node[name].(map[string]any)
		copied := copyMap(child)
		node[name] = copied
		node = copied
	}
	node[path[len(path)-1]] = value
}

func copyMap(source map[string]any) map[string]any {
	copied := make(map[string]any, len(source)+1)
	for key, value := range source {
		copied[key] = value
	}
	return copied
}
