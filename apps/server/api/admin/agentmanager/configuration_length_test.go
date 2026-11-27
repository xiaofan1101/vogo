package agentmanager

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// Agent 敏感配置、证书和运行环境在入口按服务层上限拦截：敏感配置最多 64 项、明文 64 KiB，PEM 64 KiB。
func TestAgentManagerRequestsBoundSecretsAndCertificates(t *testing.T) {
	ctx := context.Background()
	secrets := make([]SecretSettingSaveInput, 64)
	for index := range secrets {
		secrets[index] = SecretSettingSaveInput{Key: strings.Repeat("k", 128), Provider: "plaintext", Value: strings.Repeat("v", 64<<10)}
	}
	valid := ConfigurationSaveReq{
		EnvironmentId: 1, AgentType: "task", CertificateAuthorityId: 1, CertificateValidityDays: 90,
		SecretSettingsMode: "replace", SecretSettings: secrets,
	}
	if err := g.Validator().Data(valid).Run(ctx); err != nil {
		t.Fatalf("configuration at every limit rejected: %v", err)
	}
	authConfig := make(map[string]string, 65)
	for index := 0; index < 65; index++ {
		authConfig[strings.Repeat("a", index+1)] = "v"
	}
	for name, mutate := range map[string]func(*ConfigurationSaveReq){
		"secret count": func(req *ConfigurationSaveReq) {
			req.SecretSettings = append(secrets, SecretSettingSaveInput{Key: "extra"})
		},
		"secret key": func(req *ConfigurationSaveReq) {
			req.SecretSettings = []SecretSettingSaveInput{{Key: strings.Repeat("k", 129)}}
		},
		"secret value": func(req *ConfigurationSaveReq) {
			req.SecretSettings = []SecretSettingSaveInput{{Key: "k", Value: strings.Repeat("v", 64<<10+1)}}
		},
		"ciphertext": func(req *ConfigurationSaveReq) {
			req.SecretSettings = []SecretSettingSaveInput{{Key: "k", Ciphertext: strings.Repeat("c", 128<<10+1)}}
		},
		"auth fields": func(req *ConfigurationSaveReq) {
			req.SecretSettings = []SecretSettingSaveInput{{Key: "k", AuthConfig: authConfig}}
		},
		"vault url": func(req *ConfigurationSaveReq) {
			req.SecretSettings = []SecretSettingSaveInput{{Key: "k", VaultUrl: strings.Repeat("u", 2049)}}
		},
	} {
		req := valid
		mutate(&req)
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its limit must be rejected", name)
		}
	}
	pem := strings.Repeat("p", 64<<10)
	if err := g.Validator().Data(PlatformGatewayCertificateSaveReq{CertificatePem: pem, PrivateKeyPem: pem}).Run(ctx); err != nil {
		t.Fatalf("PEM at the limit rejected: %v", err)
	}
	ids := make([]int64, 101)
	for index := range ids {
		ids[index] = int64(index + 1)
	}
	for name, req := range map[string]any{
		"ca pem":           CertificateAuthoritySaveReq{EnvironmentId: 1, Name: "ca", CertificatePem: pem + "p"},
		"gateway key":      PlatformGatewayCertificateSaveReq{CertificatePem: "c", PrivateKeyPem: pem + "p"},
		"environment code": RuntimeEnvironmentSaveReq{Code: strings.Repeat("e", 65), Name: "n"},
		"tenant id":        PlatformRuntimeEnvironmentListReq{TenantId: strings.Repeat("t", 33), PageReq: PageReq{Page: 1, PageSize: 20}},
		"node ids":         NodeDeleteReq{Ids: ids},
		"diagnostic time":  DiagnosticListReq{PageReq: PageReq{Page: 1, PageSize: 20}, CollectedFrom: strings.Repeat("2", 41)},
	} {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its limit must be rejected", name)
		}
	}
}
