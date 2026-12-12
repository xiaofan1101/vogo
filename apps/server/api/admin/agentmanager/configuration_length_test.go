package agentmanager

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// Agent 证书和运行环境在入口按服务层上限拦截：PEM 64 KiB。
func TestAgentManagerRequestsBoundCertificates(t *testing.T) {
	ctx := context.Background()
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
