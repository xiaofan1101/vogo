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
	"errors"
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

type enrollmentRetryTestLogger struct {
	errors []error
	delays []string
}

func (*enrollmentRetryTestLogger) Debug(string, ...any) {}
func (*enrollmentRetryTestLogger) Info(string, ...any)  {}
func (*enrollmentRetryTestLogger) Error(string, ...any) {}

func (l *enrollmentRetryTestLogger) Warn(_ string, arguments ...any) {
	for index := 0; index+1 < len(arguments); index += 2 {
		switch arguments[index] {
		case "error":
			if value, ok := arguments[index+1].(error); ok {
				l.errors = append(l.errors, value)
			}
		case "retryAfter":
			if value, ok := arguments[index+1].(string); ok {
				l.delays = append(l.delays, value)
			}
		}
	}
}

func TestWaitForCredentialsRetriesWithOriginalErrorUntilReady(t *testing.T) {
	original := errors.New("client certificate CA is not configured")
	logger := &enrollmentRetryTestLogger{}
	attempts := 0
	err := waitForCredentials(context.Background(), time.Millisecond, 2*time.Millisecond, logger, func(context.Context) error {
		attempts++
		if attempts < 3 {
			return original
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 3 {
		t.Fatalf("credential attempts=%d want=3", attempts)
	}
	if len(logger.errors) != 2 || !errors.Is(logger.errors[0], original) || !errors.Is(logger.errors[1], original) {
		t.Fatalf("retry logs lost the original error: %#v", logger.errors)
	}
	if len(logger.delays) != 2 || logger.delays[0] != "1ms" || logger.delays[1] != "2ms" {
		t.Fatalf("retry delays=%v want=[1ms 2ms]", logger.delays)
	}
}

func TestWaitForCredentialsStopsPromptlyWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- waitForCredentials(ctx, time.Hour, time.Hour, &enrollmentRetryTestLogger{}, func(context.Context) error {
			close(started)
			return errors.New("Server unavailable")
		})
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled retry returned %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("credential retry ignored context cancellation")
	}
}

func TestCredentialEnrollmentRetryBoundsAvoidBusyLoop(t *testing.T) {
	cfg := config.Default().Server
	cfg.ReconnectMin = 100 * time.Millisecond
	cfg.ReconnectMax = 2 * time.Second
	minimum, maximum := credentialEnrollmentRetryBounds(cfg)
	if minimum != time.Second || maximum != 5*time.Second {
		t.Fatalf("retry bounds=%s..%s want=1s..5s", minimum, maximum)
	}
	if nextCredentialEnrollmentRetry(4*time.Second, maximum) != maximum || nextCredentialEnrollmentRetry(maximum, maximum) != maximum {
		t.Fatal("credential retry did not cap exponential backoff")
	}
}

func TestEnsureCredentialsKeepsExistingProvisionedIdentity(t *testing.T) {
	directory := t.TempDir()
	caPEM, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	tokenFile := filepath.Join(directory, "bearer-token")
	if err := os.WriteFile(tokenFile, []byte("existing-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Server
	cfg.URL = "wss://scheduler.example.test"
	cfg.BearerTokenFile = tokenFile
	cfg.TLS = config.TLSConfig{CAPEM: caPEM, CertFile: certFile, KeyFile: keyFile}
	if err := EnsureCredentials(context.Background(), cfg, "tenant-a", "default", "machine-a", "agent-a"); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(tokenFile); err != nil || string(raw) != "existing-token\n" {
		t.Fatalf("existing credential was unexpectedly replaced: raw=%q err=%v", raw, err)
	}
}

func TestCredentialsReadyRejectsIncompleteEnrollment(t *testing.T) {
	directory := t.TempDir()
	caPEM, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	tokenFile := filepath.Join(directory, "bearer-token")
	if err := os.WriteFile(tokenFile, []byte("existing-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Server
	cfg.BearerTokenFile = tokenFile
	cfg.TLS = config.TLSConfig{CAPEM: caPEM, CertFile: certFile, KeyFile: keyFile}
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

func TestNextCredentialRenewalDelayUsesRemainingCertificateLifetime(t *testing.T) {
	directory := t.TempDir()
	caPEM, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	delay, err := nextCredentialRenewalDelay(config.TLSConfig{CAPEM: caPEM, CertFile: certFile, KeyFile: keyFile}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if delay < 50*time.Minute || delay > 56*time.Minute {
		t.Fatalf("renewal delay=%s want the certificate renewal window before expiry", delay)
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
	serverCAPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	cfg := config.Default().Server
	cfg.URL = "wss" + strings.TrimPrefix(server.URL, "https")
	cfg.EnrollmentToken = "enrollment-secret"
	cfg.BearerTokenFile = filepath.Join(directory, "bearer-token")
	cfg.TLS = config.TLSConfig{
		CAPEM: serverCAPEM, CertFile: filepath.Join(directory, "client.crt"),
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
	serverCAPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	bearerFile := filepath.Join(directory, "bearer-token")
	if err = os.WriteFile(bearerFile, []byte("stale-node-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default().Server
	cfg.URL = "wss" + strings.TrimPrefix(server.URL, "https")
	cfg.BearerTokenFile = bearerFile
	cfg.TLS.CAPEM = serverCAPEM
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
