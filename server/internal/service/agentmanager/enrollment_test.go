package agentmanager

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func TestEnrollmentTicketIsConfigurationScopedExpiringAndTamperEvident(t *testing.T) {
	expiresAt := time.Now().UTC().Add(30 * time.Minute).Truncate(time.Second)
	token, hash, err := issueEnrollmentTicketToken("tenant-a", 42, 99, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := parseEnrollmentTicketToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.TenantID != "tenant-a" || claims.ConfigurationID != 42 || claims.TicketID != 99 || claims.ExpiresAt != expiresAt.Unix() {
		t.Fatalf("unexpected enrollment claims: %#v", claims)
	}
	if !verifyEnrollmentTicketToken(token, hash) {
		t.Fatal("issued enrollment token did not match its stored hash")
	}
	if verifyEnrollmentTicketToken(token+"x", hash) {
		t.Fatal("tampered enrollment token matched its stored hash")
	}
}

func TestConfigurationEnrollmentSettingsAreHiddenFromAgentPayload(t *testing.T) {
	settings := map[string]any{"diagnosticIntervalSeconds": 30}
	stored := storeEnrollmentSettings(settings, 77, 120)
	public, authorityID, validityDays, err := splitEnrollmentSettings(stored)
	if err != nil {
		t.Fatal(err)
	}
	if authorityID != 77 || validityDays != 120 {
		t.Fatalf("unexpected managed enrollment settings: ca=%d days=%d", authorityID, validityDays)
	}
	if _, exists := public[certificateAuthorityIDSetting]; exists {
		t.Fatal("certificate authority record ID leaked into public Agent settings")
	}
}

func TestCertificateValiditySupportsOneDayThroughTenYears(t *testing.T) {
	for _, days := range []int{1, 3650} {
		stored := storeEnrollmentSettings(map[string]any{}, 77, days)
		_, _, actual, err := splitEnrollmentSettings(stored)
		if err != nil {
			t.Fatalf("validity %d days was rejected: %v", days, err)
		}
		if actual != days {
			t.Fatalf("validity=%d, want %d", actual, days)
		}
	}
	for _, days := range []int{0, 3651} {
		stored := storeEnrollmentSettings(map[string]any{}, 77, days)
		if _, _, _, err := splitEnrollmentSettings(stored); err == nil {
			t.Fatalf("invalid validity %d days was accepted", days)
		}
	}
}

func TestCSRSigningUsesAgentOwnedPublicKeyAndConfiguredValidity(t *testing.T) {
	ca, signer := testCertificateAuthority(t)
	agentKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issued, err := issueNodeCertificateForPublicKey(
		ca, signer, &agentKey.PublicKey,
		"tenant-a", "production", "machine-a", "task", "agent-a", 30,
	)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := parseSingleCertificatePEM(issued.CertificatePEM)
	if err != nil {
		t.Fatal(err)
	}
	if !publicKeysEqual(certificate.PublicKey, &agentKey.PublicKey) {
		t.Fatal("issued certificate does not contain the CSR public key")
	}
	if certificate.NotAfter.After(time.Now().UTC().Add(31 * 24 * time.Hour)) {
		t.Fatalf("configured certificate validity was ignored: %s", certificate.NotAfter)
	}
}

func TestEnrollmentActivationRequiresTicketOrExplicitApproval(t *testing.T) {
	if nodeStatus, locatorStatus := initialEnrollmentStatus(true); nodeStatus != "offline" || locatorStatus != "active" {
		t.Fatalf("ticket enrollment status=%s locator=%s", nodeStatus, locatorStatus)
	}
	if nodeStatus, locatorStatus := initialEnrollmentStatus(false); nodeStatus != "pending" || locatorStatus != "disabled" {
		t.Fatalf("ticketless enrollment status=%s locator=%s", nodeStatus, locatorStatus)
	}
}

func TestGatewayTLSRequestsClientCertificateSoEnrollmentCanBootstrap(t *testing.T) {
	files := writeTestCertificates(t)
	config := Config{Enabled: true, CertFile: files.serverCert, KeyFile: files.serverKey}
	tlsConfig, err := loadMutualTLSConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	if tlsConfig.ClientAuth.String() != "RequestClientCert" {
		t.Fatalf("gateway TLS client auth=%s, want RequestClientCert", tlsConfig.ClientAuth)
	}
}

func testCertificateAuthority(t *testing.T) (*x509.Certificate, crypto.Signer) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-ca"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(365 * 24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(raw)
	if err != nil {
		t.Fatal(err)
	}
	return certificate, key
}

func parseSingleCertificatePEM(value string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil, x509.IncorrectPasswordError
	}
	return x509.ParseCertificate(block.Bytes)
}
