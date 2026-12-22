package agentmanager_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	agentmanagerapi "vogo/api/admin/agentmanager"
	certificateauthorityv1 "vogo/api/admin/agentmanager/certificateauthority/v1"
	diagnosticv1 "vogo/api/admin/agentmanager/diagnostic/v1"
	environmentv1 "vogo/api/admin/agentmanager/environment/v1"
	nodev1 "vogo/api/admin/agentmanager/node/v1"
	platformenvironmentv1 "vogo/api/admin/agentmanager/platformenvironment/v1"
	platformgatewaycertificatev1 "vogo/api/admin/agentmanager/platformgatewaycertificate/v1"
)

// Agent 证书和运行环境在入口按服务层上限拦截：PEM 64 KiB。
func TestAgentManagerRequestsBoundCertificates(t *testing.T) {
	ctx := context.Background()
	pem := strings.Repeat("p", 64<<10)
	if err := g.Validator().Data(platformgatewaycertificatev1.UpdateReq{CertificatePem: pem, PrivateKeyPem: pem}).Run(ctx); err != nil {
		t.Fatalf("PEM at the limit rejected: %v", err)
	}
	ids := make([]int64, 101)
	for index := range ids {
		ids[index] = int64(index + 1)
	}
	for name, req := range map[string]any{
		"ca pem":           certificateauthorityv1.CreateReq{Fields: certificateauthorityv1.Fields{EnvironmentId: 1, Name: "ca", CertificatePem: pem + "p"}},
		"gateway key":      platformgatewaycertificatev1.UpdateReq{CertificatePem: "c", PrivateKeyPem: pem + "p"},
		"environment code": environmentv1.CreateReq{Fields: environmentv1.Fields{Code: strings.Repeat("e", 65), Name: "n"}},
		"tenant id":        platformenvironmentv1.GetListReq{TenantId: strings.Repeat("t", 33), PageParams: agentmanagerapi.PageParams{Page: 1, PageSize: 20}},
		"node ids":         nodev1.DeleteReq{Ids: ids},
		"diagnostic time":  diagnosticv1.GetListReq{PageParams: agentmanagerapi.PageParams{Page: 1, PageSize: 20}, CollectedFrom: strings.Repeat("2", 41)},
	} {
		if err := g.Validator().Data(req).Run(ctx); err == nil {
			t.Errorf("%s beyond its limit must be rejected", name)
		}
	}
}
