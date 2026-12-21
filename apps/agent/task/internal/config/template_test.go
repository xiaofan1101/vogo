package config

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	agentbundle "vogo-agent-bundle"
)

func testCertificate(t *testing.T, ca bool, expiry time.Time) []byte {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: expiry,
		BasicConstraintsValid: true, IsCA: ca, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestReleaseTemplateOnlyEmbedsSharedResources(t *testing.T) {
	base, err := os.ReadFile("../../manifest/config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ca := testCertificate(t, true, time.Now().Add(time.Hour))
	base = append(base, []byte("\n# fixture-not-public\n")...)
	clean, root, err := PrepareTemplate(base, ca)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(clean, []byte("fixture-not-public")) || !bytes.Equal(root, ca) {
		t.Fatal("published non-shared data or changed root")
	}
	cfg, err := LoadContent(t.Context(), clean, root, agentbundle.BootstrapConfig{TenantID: "test", Environment: "test"}, t.TempDir())
	if err != nil || cfg.Agent.Slots != 4 || cfg.Server.ReconnectMin != 100*time.Millisecond || cfg.Agent.Labels["region"] != "local" || cfg.Logger.RotateBackupExpire != 168*time.Hour {
		t.Fatal("normalized template does not load with the documented settings", err)
	}
}

func TestReleaseTemplateRejectsNonPublicInputs(t *testing.T) {
	ca := testCertificate(t, true, time.Now().Add(time.Hour))
	const base = "server:\n  url: wss://scheduler.example.test\n"
	const marker = "fixture-not-public"
	for _, bad := range []string{
		base + "  enrollmentToken: " + marker, base + "  tls: {keyFile: " + marker + "}", base + "agent: {tenantId: " + marker + "}",
		base + "agent: {machineId: " + marker + "}", base + "agent: {id: " + marker + "}", base + "unknown: " + marker,
		base + "agent: {labels: {access_token: " + marker + "}}", base + "agent: {slots: 0}",
		base + "---\nserver: " + marker, base + "  url: wss://other.example.test",
		"server: {url: 'wss://test:" + marker + "@example.org'}", "server: {url: 'wss://example.org?key=" + marker + "'}",
	} {
		clean, root, err := PrepareTemplate([]byte(bad), ca)
		if err == nil || strings.Contains(err.Error(), marker) || len(clean)+len(root) != 0 {
			t.Error("must reject non-shared configuration without revealing the input")
		}
	}
	private := []byte("-----BEGIN PRIVATE KEY-----\n" + marker + "\n-----END PRIVATE KEY-----\n")
	for _, bad := range [][]byte{private, append(private, ca...), append(bytes.Clone(ca), private...), append(bytes.Clone(ca), ca...),
		[]byte(testRootCertificatePEM), testCertificate(t, false, time.Now().Add(time.Hour)), testCertificate(t, true, time.Now().Add(-time.Minute))} {
		clean, root, err := PrepareTemplate([]byte(base), bad)
		if err == nil || strings.Contains(err.Error(), marker) || len(clean)+len(root) != 0 {
			t.Error("must reject non-root input without publishing any bytes")
		}
	}
}
