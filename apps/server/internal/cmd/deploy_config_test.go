package cmd

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/configenv"
	"vogo/internal/observability"
)

// deploy/ 是生产部署文件（相对本包目录在仓库根的 deploy/）。生产配置模板只放非敏感项，密钥全部由环境变量注入；
// 按部署手册复制模板、注入密钥后必须一次通过生产启动检查。新增配置项或环境变量绑定时，这里的测试提醒同步部署文件。
var deployDir = filepath.Join("..", "..", "..", "..", "deploy")

// deployConfigTemplates 是两套部署方案的配置模板：Docker Compose（密钥来自 .env）与物理机 systemd（密钥来自 vogo.env）。
var deployConfigTemplates = []string{"config.example.yaml", filepath.Join("systemd", "config.example.yaml")}

// standaloneSecretEnvs 是不经 configenv 绑定、由各模块直接读取的必填密钥环境变量。
var standaloneSecretEnvs = []string{"VOGO_JOB_CENTER_AES_KEY", "VOGO_AGENT_MANAGER_AES_KEY", "VOGO_ACCOUNT_MFA_AES_KEY", "VOGO_MEMBER_IDENTITY_HASH_KEY"}

func readDeployFile(t *testing.T, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(deployDir, name))
	if err != nil {
		t.Fatalf("read deploy/%s: %v", name, err)
	}
	return content
}

func loadDeployTemplate(t *testing.T, name string) *gjson.Json {
	t.Helper()
	template, err := gjson.LoadContent(readDeployFile(t, name))
	if err != nil {
		t.Fatalf("parse deploy/%s: %v", name, err)
	}
	return template
}

func collectLeafPaths(prefix string, node map[string]any, paths *[]string) {
	for key, value := range node {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		if child, ok := value.(map[string]any); ok && len(child) > 0 {
			collectLeafPaths(path, child, paths)
			continue
		}
		*paths = append(*paths, path)
	}
}

// 仓库开发配置里的每一项都要出现在生产模板里，避免模板漏掉新配置而在生产悄悄使用代码默认值。
func TestDeployConfigTemplateCoversRepositoryConfig(t *testing.T) {
	development, err := gjson.Load(filepath.Join("..", "..", "manifest", "config", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	collectLeafPaths("", development.Map(), &paths)
	sort.Strings(paths)
	for _, name := range deployConfigTemplates {
		template := loadDeployTemplate(t, name)
		for _, path := range paths {
			if !template.Contains(path) {
				t.Errorf("deploy/%s 缺少配置项 %s", name, path)
			}
		}
	}
}

// 模板里也不能留仓库配置已经删掉的配置项，否则运维会以为它还起作用。
func TestDeployConfigTemplateHasNoRemovedKeys(t *testing.T) {
	development, err := gjson.Load(filepath.Join("..", "..", "manifest", "config", "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range deployConfigTemplates {
		var paths []string
		collectLeafPaths("", loadDeployTemplate(t, name).Map(), &paths)
		sort.Strings(paths)
		for _, path := range paths {
			if !development.Contains(path) {
				t.Errorf("deploy/%s 的 %s 不在仓库配置 manifest/config/config.yaml 里", name, path)
			}
		}
	}
}

// 模板不能带任何密钥；同源部署不需要跨域白名单，可信代理由 compose 或 systemd 的环境变量注入。
func TestDeployConfigTemplateHoldsNoSecrets(t *testing.T) {
	keys := []string{"jobCenter.configAesKey", "agentManager.encryption.aesKey", "accountMfa.aesKey"}
	for _, binding := range configenv.SecretBindings() {
		keys = append(keys, binding.Key)
	}
	for _, name := range deployConfigTemplates {
		template := loadDeployTemplate(t, name)
		for _, key := range keys {
			if !template.Contains(key) {
				t.Errorf("deploy/%s 缺少 %s（留空，由环境变量注入）", name, key)
			} else if value := template.Get(key).String(); value != "" {
				t.Errorf("deploy/%s 的 %s 必须留空，由环境变量注入", name, key)
			}
		}
		for _, key := range []string{"server.cors.allowedOrigins", "server.trustedProxyCidrs", "jobCenter.configAesPreviousKeys", "agentManager.encryption.previousKeys", "accountMfa.aesPreviousKeys"} {
			if !template.Get(key).IsEmpty() {
				t.Errorf("deploy/%s 的 %s 必须为空", name, key)
			}
		}
	}
}

// 每个密钥环境变量都要列在 .env.example 并由 docker-compose.yml 传给容器，也要列在物理机的 vogo.env.example
// （vogo-server.service 以 EnvironmentFile 整体读入）。
func TestDeployFilesInjectEverySecret(t *testing.T) {
	envExample := string(readDeployFile(t, ".env.example"))
	systemdEnvExample := string(readDeployFile(t, filepath.Join("systemd", "vogo.env.example")))
	compose := string(readDeployFile(t, "docker-compose.yml"))
	names := append([]string(nil), standaloneSecretEnvs...)
	for _, binding := range configenv.SecretBindings() {
		names = append(names, binding.Env)
	}
	for _, name := range names {
		if !strings.Contains(envExample, "\n"+name+"=\n") {
			t.Errorf("deploy/.env.example 缺少变量 %s", name)
		}
		if !strings.Contains(systemdEnvExample, "\n"+name+"=\n") {
			t.Errorf("deploy/systemd/vogo.env.example 缺少变量 %s", name)
		}
		if !strings.Contains(compose, name+": ${"+name) {
			t.Errorf("deploy/docker-compose.yml 没有把 %s 传给容器", name)
		}
	}
}

// 按部署手册：模板 + .env 注入的随机密钥，必须通过支付、配置中心密钥和跨域白名单的生产启动检查。
func TestDeployConfigTemplatePassesProductionChecks(t *testing.T) {
	environment := map[string]string{
		"VOGO_PAYMENT_CONFIG_AES_KEY": "0123456789abcdef0123456789abcdef",
		"VOGO_CONFIG_CENTER_AES_KEY":  "fedcba9876543210fedcba9876543210",
	}
	previous := g.Cfg().GetAdapter()
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
	// 二次验证密钥不经 configenv 绑定，由模块直接读取环境变量。
	t.Setenv("VOGO_ACCOUNT_MFA_AES_KEY", "00112233445566778899aabbccddeeff")
	t.Setenv("VOGO_ACCOUNT_MFA_AES_KEY_ID", "")
	t.Setenv("VOGO_ACCOUNT_MFA_AES_PREVIOUS_KEYS", "")
	for _, name := range deployConfigTemplates {
		base, err := gcfg.NewAdapterContent(string(readDeployFile(t, name)))
		if err != nil {
			t.Fatal(err)
		}
		g.Cfg().SetAdapter(configenv.NewAdapter(base, func(name string) (string, bool) {
			value, ok := environment[name]
			return value, ok
		}))
		if err = validateServiceStartupConfig(context.Background(), "product"); err != nil {
			t.Fatalf("部署模板 deploy/%s 加环境变量密钥未通过生产启动检查: %v", name, err)
		}
	}
}

// 物理机模板开启只监听本机的指标端点（本机 Prometheus 抓取，不需要令牌）、关闭链路追踪；Docker 模板两项都关闭：
// 容器里的回环地址宿主机访问不到。两份模板都要通过启动时的指标与链路追踪配置检查。
func TestDeployConfigTemplatesConfigureObservability(t *testing.T) {
	t.Setenv(observability.MetricsTokenEnv, "")
	previous := g.Cfg().GetAdapter()
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
	for name, wantMetrics := range map[string]bool{
		"config.example.yaml":                           false,
		filepath.Join("systemd", "config.example.yaml"): true,
	} {
		adapter, err := gcfg.NewAdapterContent(string(readDeployFile(t, name)))
		if err != nil {
			t.Fatal(err)
		}
		g.Cfg().SetAdapter(adapter)
		config, err := observability.LoadConfig(context.Background())
		if err != nil {
			t.Fatalf("deploy/%s 未通过指标与链路追踪配置检查: %v", name, err)
		}
		if config.Metrics.Enabled != wantMetrics || config.Tracing.Enabled {
			t.Errorf("deploy/%s metrics.enabled=%t tracing.enabled=%t, want %t/false", name, config.Metrics.Enabled, config.Tracing.Enabled, wantMetrics)
		}
	}
}
