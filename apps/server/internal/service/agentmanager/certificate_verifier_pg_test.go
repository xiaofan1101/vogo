package agentmanager

import (
	"context"
	"crypto/x509"
	"testing"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/bizfixture"
)

func enrolledCertificate(t *testing.T, result *agentEnrollmentResult) *x509.Certificate {
	t.Helper()
	certificate, err := parseSingleCertificatePEM(result.CertificatePEM)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}

// Agent 握手时（verifyClientCertificate）和之后每秒、每条上行消息前的重新认证（verifyClientCertificateState），都按证书指纹查
// 这台节点当前启用的证书和签发它的 CA（loadTrustedCertificate）。带票据接入拿到的证书要能通过；证书绑定机器，换一台机器的身份不认；
// 节点重新接入换证后旧证书立刻失效；节点被停用后，已建立的连接在下一次重新认证时断开。
func TestClientCertificateIsTrustedOnlyWhileTheNodeHoldsItPostgres(t *testing.T) {
	f := newAgentFixture(t)
	ctx := context.Background()
	key := newAgentKey(t)
	first, err := f.enroll(t, f.token, "verify-agent", key)
	if err != nil {
		t.Fatal(err)
	}
	oldCertificate := enrolledCertificate(t, first)
	identity := f.identity(t, "verify-agent")
	if err = f.service.verifyClientCertificate(ctx, identity, oldCertificate); err != nil {
		t.Fatalf("the certificate issued at enrollment must be trusted at handshake: %v", err)
	}
	connected := identity
	connected.CertificateFingerprint = certificateFingerprint(oldCertificate)
	if err = f.service.verifyClientCertificateState(ctx, connected); err != nil {
		t.Fatalf("an open connection with the current certificate must pass reauthentication: %v", err)
	}
	elsewhere := identity
	elsewhere.MachineId = "another-machine"
	if err = bizfixture.ExpectClientError(f.service.verifyClientCertificate(ctx, elsewhere, oldCertificate), "agent.client_certificate_unavailable"); err != nil {
		t.Fatalf("the certificate presented under another machine's identity: %v", err)
	}

	// 同一节点用原私钥重新接入（用过的票据只允许原节点重试）：签发新证书，旧证书吊销。
	second, err := f.enroll(t, f.token, "verify-agent", key)
	if err != nil {
		t.Fatal(err)
	}
	newCertificate := enrolledCertificate(t, second)
	if err = bizfixture.ExpectClientError(f.service.verifyClientCertificate(ctx, identity, oldCertificate), "agent.client_certificate_unavailable"); err != nil {
		t.Fatalf("handshake with the replaced certificate: %v", err)
	}
	if err = bizfixture.ExpectClientError(f.service.verifyClientCertificateState(ctx, connected), "agent.client_certificate_unavailable"); err != nil {
		t.Fatalf("reauthenticating a connection opened with the replaced certificate: %v", err)
	}
	if err = f.service.verifyClientCertificate(ctx, identity, newCertificate); err != nil {
		t.Fatalf("the re-issued certificate must be trusted: %v", err)
	}

	if err = f.service.NodeStatus(platformAdmin(), agentmodel.NodeStatusInput{Ids: []int64{identity.AgentRecordId}, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	connected.CertificateFingerprint = certificateFingerprint(newCertificate)
	if err = bizfixture.ExpectClientError(f.service.verifyClientCertificateState(ctx, connected), "agent.client_certificate_unavailable"); err != nil {
		t.Fatalf("reauthenticating a disabled node: %v", err)
	}
}
