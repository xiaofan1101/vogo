package client

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vogo-task-agent/internal/config"
)

func TestEnsureCredentialsKeepsExistingProvisionedIdentity(t *testing.T) {
	directory := t.TempDir()
	caFile, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	tokenFile := filepath.Join(directory, "bearer-token")
	if err := os.WriteFile(tokenFile, []byte("existing-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Server
	cfg.URL = "wss://scheduler.example.test"
	cfg.BearerTokenFile = tokenFile
	cfg.TLS = config.TLSConfig{CAFile: caFile, CertFile: certFile, KeyFile: keyFile}
	if err := EnsureCredentials(context.Background(), cfg, "tenant-a", "default", "machine-a", "agent-a"); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(tokenFile); err != nil || string(raw) != "existing-token\n" {
		t.Fatalf("existing credential was unexpectedly replaced: raw=%q err=%v", raw, err)
	}
}

func TestCredentialsReadyRejectsIncompleteEnrollment(t *testing.T) {
	directory := t.TempDir()
	caFile, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	tokenFile := filepath.Join(directory, "bearer-token")
	if err := os.WriteFile(tokenFile, []byte("existing-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Server
	cfg.BearerTokenFile = tokenFile
	cfg.TLS = config.TLSConfig{CAFile: caFile, CertFile: certFile, KeyFile: keyFile}
	if err := os.WriteFile(certFile+".enrollment-pending", []byte("pending\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ready, err := credentialsReady(cfg, "tenant-a", "default", "machine-a", "agent-a")
	if err != nil {
		t.Fatal(err)
	}
	if ready {
		t.Fatal("an incomplete enrollment must be retried")
	}
}

func TestEnrollmentAuthorizationAllowsTicketlessPendingRegistration(t *testing.T) {
	cfg := config.Default().Server
	cfg.BearerTokenFile = filepath.Join(t.TempDir(), "not-issued-yet")
	token, ticketUsed, err := enrollmentAuthorization(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" || ticketUsed {
		t.Fatalf("ticketless authorization token=%q ticketUsed=%v", token, ticketUsed)
	}
}

func TestEnrollmentMaterialUsesAgentOwnedP256Key(t *testing.T) {
	keyPEM, csrPEM, err := createEnrollmentMaterial("agent-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(keyPEM) == 0 || len(csrPEM) == 0 {
		t.Fatal("enrollment material is empty")
	}
	if err := validateEnrollmentMaterial(keyPEM, csrPEM, "agent-a"); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureCredentialsBootstrapsThroughTLSAndPersistsAgentOwnedIdentity(t *testing.T) {
	ca, caKey := testEnrollmentCA(t)
	var expectedKeyFile string
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skip("sandbox does not allow opening a loopback listener")
		}
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path != enrollmentPath || request.Header.Get("Authorization") != "Bearer enrollment-secret" {
			http.Error(response, "unexpected request", http.StatusUnauthorized)
			return
		}
		var input enrollmentRequest
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			t.Error(err)
			http.Error(response, "invalid body", http.StatusBadRequest)
			return
		}
		if strings.Contains(input.CSRPEM, "PRIVATE KEY") {
			t.Error("Agent private key was sent to the enrollment endpoint")
		}
		if _, err := os.Stat(expectedKeyFile); err != nil {
			t.Errorf("Agent private key was not durable before enrollment: %v", err)
		}
		certificatePEM := signEnrollmentCSR(t, ca, caKey, input.CSRPEM)
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(enrollmentResponse{
			Code: 0, Message: "success",
			Data: &enrollmentResult{BearerToken: "node-secret", CertificatePEM: certificatePEM,
				CertificateNotAfter: time.Now().UTC().Add(30 * 24 * time.Hour).Format(time.RFC3339Nano)},
		})
	}))
	server.Listener = listener
	server.StartTLS()
	defer server.Close()

	directory := t.TempDir()
	serverCAFile := filepath.Join(directory, "server-ca.crt")
	serverCAPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(serverCAFile, serverCAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	enrollmentTokenFile := filepath.Join(directory, "enrollment-token")
	if err := os.WriteFile(enrollmentTokenFile, []byte("enrollment-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Server
	cfg.URL = "wss" + strings.TrimPrefix(server.URL, "https")
	cfg.EnrollmentTokenFile = enrollmentTokenFile
	cfg.BearerTokenFile = filepath.Join(directory, "bearer-token")
	cfg.TLS = config.TLSConfig{
		CAFile: serverCAFile, CertFile: filepath.Join(directory, "client.crt"),
		KeyFile: filepath.Join(directory, "client.key"),
	}
	expectedKeyFile = cfg.TLS.KeyFile
	if err := EnsureCredentials(context.Background(), cfg, "tenant-a", "default", "machine-a", "agent-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg.TLS.CertFile + ".enrollment-pending"); !os.IsNotExist(err) {
		t.Fatalf("enrollment marker was not removed: %v", err)
	}
	if raw, err := os.ReadFile(cfg.BearerTokenFile); err != nil || string(raw) != "node-secret\n" {
		t.Fatalf("persisted node credential=%q err=%v", raw, err)
	}
	pair, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(pair.Certificate) != 1 {
		t.Fatalf("persisted certificate chain length=%d", len(pair.Certificate))
	}
}

func TestEnrollmentRetriesWithoutStaleNodeCredential(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skip("sandbox does not allow opening a loopback listener")
		}
		t.Fatal(err)
	}
	requests := 0
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests++
		response.Header().Set("Content-Type", "application/json")
		if requests == 1 {
			if request.Header.Get("Authorization") != "Bearer stale-node-token" {
				t.Errorf("first enrollment authorization=%q", request.Header.Get("Authorization"))
			}
			response.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(response).Encode(enrollmentResponse{Code: 10004, Message: "expired"})
			return
		}
		if request.Header.Get("Authorization") != "" {
			t.Errorf("recovery enrollment retained stale authorization=%q", request.Header.Get("Authorization"))
		}
		_ = json.NewEncoder(response).Encode(enrollmentResponse{
			Code: 0, Message: "success", Data: &enrollmentResult{BearerToken: "recovered-node-token", CertificatePEM: "certificate"},
		})
	}))
	server.Listener = listener
	server.StartTLS()
	defer server.Close()

	directory := t.TempDir()
	serverCAFile := filepath.Join(directory, "server-ca.crt")
	serverCAPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err = os.WriteFile(serverCAFile, serverCAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	bearerFile := filepath.Join(directory, "bearer-token")
	if err = os.WriteFile(bearerFile, []byte("stale-node-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Server
	cfg.URL = "wss" + strings.TrimPrefix(server.URL, "https")
	cfg.BearerTokenFile = bearerFile
	cfg.TLS.CAFile = serverCAFile
	result, err := requestEnrollment(context.Background(), cfg, "tenant-a", "default", "machine-a", "agent-a", "csr")
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 || result.BearerToken != "recovered-node-token" {
		t.Fatalf("stale credential recovery requests=%d result=%#v", requests, result)
	}
}

func testEnrollmentCA(t *testing.T) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Agent enrollment CA"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(365 * 24 * time.Hour),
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

func signEnrollmentCSR(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, value string) string {
	t.Helper()
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		t.Fatal("missing enrollment CSR")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil {
		t.Fatalf("invalid enrollment CSR: %v", err)
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: csr.Subject,
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(30 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/environment/default/machine/machine-a/agent/task/agent-a"}},
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, ca, csr.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}))
}
