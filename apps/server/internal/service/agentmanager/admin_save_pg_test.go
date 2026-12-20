package agentmanager

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/bizfixture"
)

// certificateAuthorityPEM 把测试 CA 的证书和私钥编码成管理员在页面上粘贴的 PEM。
func certificateAuthorityPEM(t *testing.T, certificate *x509.Certificate, key crypto.Signer) (string, string) {
	t.Helper()
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
}

// certificateAuthorityID 是夹具环境里那张启用的客户端 CA（夹具配置绑定的就是它）。
func (f agentFixture) certificateAuthorityID(t *testing.T) int64 {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT id FROM shared.agent_certificate_authority WHERE tenant_id='default' AND runtime_environment_id=$1 AND name='hardening CA'",
		f.environmentID)
	if err != nil || value.Int64() == 0 {
		t.Fatalf("fixture CA: id=%v err=%v", value, err)
	}
	return value.Int64()
}

func (f agentFixture) certificateAuthorityFingerprint(t *testing.T, authorityID int64) string {
	t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT fingerprint FROM shared.agent_certificate_authority WHERE tenant_id='default' AND id=$1", authorityID)
	if err != nil {
		t.Fatal(err)
	}
	return value.String()
}

// 管理员换 CA 证书（用同一个编号保存另一张证书）：还没给节点签过证书的 CA 可以换，换完库里是新证书和新指纹；
// 已有启用的节点证书时必须拒绝，否则这些节点的证书链再也验证不过，全部掉线。
func TestCertificateAuthorityReplacementIsBlockedByActiveNodeCertificatesPostgres(t *testing.T) {
	f := newAgentFixture(t)
	ctx := platformAdmin()
	firstCertificate, firstKey := testCertificateAuthority(t)
	certificatePEM, keyPEM := certificateAuthorityPEM(t, firstCertificate, firstKey)
	unused, err := f.service.CertificateAuthorityCreate(ctx, agentmodel.CertificateAuthorityCreateInput{
		RuntimeEnvironmentId: f.environmentID, Name: "rotating CA", CertificatePem: certificatePEM, PrivateKeyPem: keyPEM, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	replacement, replacementKey := testCertificateAuthority(t)
	certificatePEM, keyPEM = certificateAuthorityPEM(t, replacement, replacementKey)
	if _, err = f.service.CertificateAuthorityUpdate(ctx, agentmodel.CertificateAuthorityUpdateInput{Id: unused, CertificateAuthorityCreateInput: agentmodel.CertificateAuthorityCreateInput{RuntimeEnvironmentId: f.environmentID, Name: "rotating CA", CertificatePem: certificatePEM, PrivateKeyPem: keyPEM, Enabled: true}}); err != nil {
		t.Fatalf("a CA that never signed a node certificate must be replaceable: %v", err)
	}
	if got := f.certificateAuthorityFingerprint(t, unused); got != x509Fingerprint(replacement) {
		t.Fatalf("the replaced CA must store the new certificate, fingerprint=%s", got)
	}

	if _, err = f.enroll(t, f.token, "ca-holder", newAgentKey(t)); err != nil {
		t.Fatal(err)
	}
	inUse := f.certificateAuthorityID(t)
	before := f.certificateAuthorityFingerprint(t, inUse)
	other, otherKey := testCertificateAuthority(t)
	certificatePEM, keyPEM = certificateAuthorityPEM(t, other, otherKey)
	_, err = f.service.CertificateAuthorityUpdate(ctx, agentmodel.CertificateAuthorityUpdateInput{Id: inUse, CertificateAuthorityCreateInput: agentmodel.CertificateAuthorityCreateInput{RuntimeEnvironmentId: f.environmentID, Name: "hardening CA", CertificatePem: certificatePEM, PrivateKeyPem: keyPEM, Enabled: true}})
	if err = bizfixture.ExpectClientError(err, "agent.ca_has_active_certificates"); err != nil {
		t.Fatalf("replacing a CA with an enabled node certificate: %v", err)
	}
	if got := f.certificateAuthorityFingerprint(t, inUse); got != before {
		t.Fatalf("a refused replacement must keep the CA certificate, fingerprint %s -> %s", before, got)
	}
}

// 运行环境的 Task Agent 配置被删掉（进了回收站）后，管理员重新保存配置：按「环境 + 类型」找不到未删除的配置，就新建一份。
// 新配置用默认的诊断参数、修订号从 1 起，并绑定所选的客户端 CA 和证书有效期；之后接入的节点按它签发证书。
func TestConfigurationSaveCreatesTheMissingEnvironmentConfigurationPostgres(t *testing.T) {
	f := newAgentFixture(t)
	authority := f.certificateAuthorityID(t)
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.agent_configuration SET deleted_at=NOW() WHERE tenant_id='default' AND id=$1", f.configurationID); err != nil {
		t.Fatal(err)
	}
	const validityDays = 30
	id, err := f.service.ConfigurationCreate(platformAdmin(), agentmodel.ConfigurationCreateInput{
		RuntimeEnvironmentId: f.environmentID, AgentType: agentmodel.AgentTypeTask,
		CertificateAuthorityId: authority, CertificateValidityDays: validityDays, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if id == 0 || id == f.configurationID {
		t.Fatalf("saving without a live configuration must create a new one, got id %d", id)
	}
	row, err := g.DB().GetOne(context.Background(), `SELECT revision,status,route_strategy,block_strategy,max_concurrency,settings
		FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1 AND runtime_environment_id=$2 AND deleted_at IS NULL`, id, f.environmentID)
	if err != nil {
		t.Fatal(err)
	}
	if row.IsEmpty() || row["revision"].Int() != 1 || row["status"].String() != "enabled" || row["route_strategy"].String() != "round_robin" ||
		row["block_strategy"].String() != "serial" || row["max_concurrency"].Int() != 100 {
		t.Fatalf("the new configuration must start at revision 1 with the default routing, got %v", row)
	}
	settings, err := jsonObject(gjson.New(row["settings"].String()))
	if err != nil {
		t.Fatal(err)
	}
	public, storedAuthority, storedDays, err := splitEnrollmentSettings(settings)
	if err != nil {
		t.Fatal(err)
	}
	if storedAuthority != authority || storedDays != validityDays ||
		gjson.New(public).Get("diagnosticIntervalSeconds").Int() != 30 || gjson.New(public).Get("diagnosticRetentionDays").Int() != 30 {
		t.Fatalf("the new configuration must bind CA %d for %d days with default diagnostics, got ca=%d days=%d public=%v",
			authority, validityDays, storedAuthority, storedDays, public)
	}

	result, err := f.enroll(t, "", "after-recreate", newAgentKey(t))
	if err != nil {
		t.Fatalf("a node must be able to enroll through the recreated configuration: %v", err)
	}
	certificate, err := parseSingleCertificatePEM(result.CertificatePEM)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Now().Add(validityDays * 24 * time.Hour); certificate.NotAfter.Before(want.Add(-time.Hour)) || certificate.NotAfter.After(want.Add(time.Hour)) {
		t.Fatalf("the node certificate must follow the recreated configuration's %d-day validity, not after %s", validityDays, certificate.NotAfter)
	}
}
