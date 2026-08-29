package agentmanager

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"crypto/tls"

	"github.com/gorilla/websocket"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/security/agentsecret"
)

type fakeProvider struct{}

func (fakeProvider) AgentType() string { return agentmodel.AgentTypeTask }

func (fakeProvider) Authenticate(_ context.Context, bearer, claimedAgentID string) (agentmodel.Identity, error) {
	if bearer != "test-token" {
		return agentmodel.Identity{}, publicAuthError("invalid token")
	}
	return agentmodel.Identity{
		TenantId: "tenant-a", RuntimeEnvironmentId: 1, EnvironmentCode: "default",
		MachineId: "machine-a", AgentType: agentmodel.AgentTypeTask, AgentId: claimedAgentID,
	}, nil
}

func (fakeProvider) Reauthenticate(_ context.Context, _ agentmodel.Identity) error { return nil }

func (fakeProvider) Control(_ context.Context, _ agentmodel.Identity) ([]agentmodel.Outbound, error) {
	return nil, nil
}

func (fakeProvider) Handle(_ context.Context, _ agentmodel.Identity, message Message) (any, []agentmodel.Outbound, error) {
	return map[string]any{"received": message.Type}, nil, nil
}

func TestGatewayRequiresMTLSRejectsBrowserOriginAndServesProtocolV1(t *testing.T) {
	files := writeTestCertificates(t)
	t.Setenv("VOGO_AGENT_MANAGER_ENABLED", "true")
	t.Setenv("VOGO_AGENT_MANAGER_ADDRESS", "127.0.0.1:0")
	t.Setenv("VOGO_AGENT_MANAGER_CERT_FILE", files.serverCert)
	t.Setenv("VOGO_AGENT_MANAGER_KEY_FILE", files.serverKey)
	t.Setenv("VOGO_AGENT_MANAGER_CLIENT_CA_FILE", files.caCert)

	service := New()
	service.encryptionMigrator = func(context.Context, agentsecret.Keyring) error { return nil }
	service.certificateVerifier = func(context.Context, agentmodel.Identity, *x509.Certificate) error { return nil }
	service.certificateStateVerifier = func(context.Context, agentmodel.Identity) error { return nil }
	if err := service.RegisterProvider(fakeProvider{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := service.Start(ctx); err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skip("sandbox does not allow opening a loopback listener")
		}
		t.Fatal(err)
	}
	if service.Address() == "" && service.gatewayRuntimeStatus().Reason == "gateway_start_failed" {
		t.Skip("sandbox does not allow opening a loopback listener")
	}
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Second)
		defer shutdownCancel()
		_ = service.Stop(shutdownCtx)
	}()

	rootCAs := x509.NewCertPool()
	caPEM, err := os.ReadFile(files.caCert)
	if err != nil || !rootCAs.AppendCertsFromPEM(caPEM) {
		t.Fatal("failed to load test CA")
	}
	baseURL := "wss://" + service.Address() + websocketPathPrefix + string(agentmodel.ChannelReport)
	headers := http.Header{
		"Authorization":            []string{"Bearer test-token"},
		"X-Agent-ID":               []string{"agent-a"},
		"X-Agent-Machine-ID":       []string{"machine-a"},
		"X-Agent-Tenant-ID":        []string{"tenant-a"},
		"X-Agent-Type":             []string{agentmodel.AgentTypeTask},
		"X-Agent-Environment":      []string{"default"},
		"X-Agent-Protocol-Version": []string{agentmodel.ProtocolVersion},
	}

	withoutClientCertificate := websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: rootCAs, MinVersion: tls.VersionTLS13}}
	if connection, _, dialErr := withoutClientCertificate.Dial(baseURL, headers); dialErr == nil {
		_ = connection.Close()
		t.Fatal("gateway accepted a client without a certificate")
	}

	enrollmentClient := &http.Client{
		Timeout: time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{
			RootCAs: rootCAs, MinVersion: tls.VersionTLS13,
		}},
	}
	enrollmentRequest, err := http.NewRequest(http.MethodPost, "https://"+service.Address()+enrollmentPath, strings.NewReader(`{"csrPem":"invalid"}`))
	if err != nil {
		t.Fatal(err)
	}
	enrollmentRequest.Header.Set("Content-Type", "application/json")
	enrollmentRequest.Header.Set("X-Agent-ID", "agent-a")
	enrollmentRequest.Header.Set("X-Agent-Machine-ID", "machine-a")
	enrollmentRequest.Header.Set("X-Agent-Tenant-ID", "tenant-a")
	enrollmentRequest.Header.Set("X-Agent-Type", agentmodel.AgentTypeTask)
	enrollmentRequest.Header.Set("X-Agent-Environment", "default")
	enrollmentRequest.Header.Set("X-Agent-Protocol-Version", agentmodel.ProtocolVersion)
	enrollmentResponse, err := enrollmentClient.Do(enrollmentRequest)
	if err != nil {
		t.Fatalf("automatic enrollment endpoint must be reachable before a client certificate exists: %v", err)
	}
	_ = enrollmentResponse.Body.Close()
	if enrollmentResponse.StatusCode != http.StatusBadRequest {
		t.Fatalf("ticketless enrollment request status=%d, want %d", enrollmentResponse.StatusCode, http.StatusBadRequest)
	}

	wrongClient := loadClientCertificate(t, files.wrongClientCert, files.wrongClientKey)
	wrongDialer := websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: rootCAs, Certificates: []tls.Certificate{wrongClient}, MinVersion: tls.VersionTLS13}}
	if connection, response, dialErr := wrongDialer.Dial(baseURL, headers); dialErr == nil {
		_ = connection.Close()
		t.Fatal("gateway accepted a certificate bound to another Agent ID")
	} else if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("certificate identity mismatch status = %#v, error = %v", response, dialErr)
	}

	wrongTypeClient := loadClientCertificate(t, files.wrongTypeClientCert, files.wrongTypeClientKey)
	wrongTypeDialer := websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: rootCAs, Certificates: []tls.Certificate{wrongTypeClient}, MinVersion: tls.VersionTLS13}}
	if connection, response, dialErr := wrongTypeDialer.Dial(baseURL, headers); dialErr == nil {
		_ = connection.Close()
		t.Fatal("gateway accepted a certificate bound to another Agent type")
	} else if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("certificate Agent type mismatch status = %#v, error = %v", response, dialErr)
	}

	clientCertificate := loadClientCertificate(t, files.clientCert, files.clientKey)
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: rootCAs, Certificates: []tls.Certificate{clientCertificate}, MinVersion: tls.VersionTLS13}}
	originHeaders := headers.Clone()
	originHeaders.Set("Origin", "https://browser.example")
	if connection, response, dialErr := dialer.Dial(baseURL, originHeaders); dialErr == nil {
		_ = connection.Close()
		t.Fatal("gateway accepted a browser Origin")
	} else if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("browser Origin rejection status = %#v, error = %v", response, dialErr)
	}

	connection, response, err := dialer.Dial(baseURL, headers)
	if err != nil {
		t.Fatalf("valid mTLS Agent connection failed, response=%#v error=%v", response, err)
	}
	defer connection.Close()
	payload, _ := json.Marshal(map[string]string{"agentId": "agent-a"})
	request := agentmodel.Envelope{ID: "request-1", Type: agentmodel.MessageRegister, Payload: payload}
	if err = connection.WriteJSON(request); err != nil {
		t.Fatal(err)
	}
	var result agentmodel.Envelope
	if err = connection.ReadJSON(&result); err != nil {
		t.Fatal(err)
	}
	if result.ID != request.ID || result.Type != agentmodel.MessageRegister+".result" || result.Error != nil {
		t.Fatalf("unexpected protocol v1 response: %#v", result)
	}
}

func TestGatewayRejectsCertificateForSameAgentInAnotherTenant(t *testing.T) {
	certificate := &x509.Certificate{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/environment/default/machine/machine-a/agent/task/agent-a"}}}
	if certificateMatchesAgent(certificate, "tenant-b", "default", "machine-a", agentmodel.AgentTypeTask, "agent-a") {
		t.Fatal("a certificate for another tenant must not satisfy the mTLS identity check")
	}
}

type testCertificateFiles struct {
	caCert              string
	serverCert          string
	serverKey           string
	clientCert          string
	clientKey           string
	wrongClientCert     string
	wrongClientKey      string
	wrongTypeClientCert string
	wrongTypeClientKey  string
}

func writeTestCertificates(t *testing.T) testCertificateFiles {
	t.Helper()
	directory := t.TempDir()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Minute)
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-ca"}, NotBefore: now,
		NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCertificate, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	files := testCertificateFiles{caCert: filepath.Join(directory, "ca.crt")}
	writePEM(t, files.caCert, "CERTIFICATE", caDER)
	files.serverCert, files.serverKey = writeLeafCertificate(t, directory, "server", "vogo-agent-server", "", caCertificate, caKey, true)
	appendPEM(t, files.serverCert, "CERTIFICATE", caDER)
	files.clientCert, files.clientKey = writeLeafCertificate(t, directory, "client", "agent-a", agentmodel.AgentTypeTask, caCertificate, caKey, false)
	files.wrongClientCert, files.wrongClientKey = writeLeafCertificate(t, directory, "wrong-client", "agent-b", agentmodel.AgentTypeTask, caCertificate, caKey, false)
	files.wrongTypeClientCert, files.wrongTypeClientKey = writeLeafCertificate(t, directory, "wrong-type-client", "agent-a", "other", caCertificate, caKey, false)
	return files
}

func writeLeafCertificate(t *testing.T, directory, name, commonName, agentType string, ca *x509.Certificate, caKey *ecdsa.PrivateKey, server bool) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 62)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: commonName}, NotBefore: time.Now().Add(-time.Minute),
		NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
	}
	if server {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		template.DNSNames = []string{"localhost"}
		template.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	} else {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		template.URIs = []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/environment/default/machine/machine-a/agent/" + agentType + "/" + commonName}}
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(directory, name+".crt")
	keyPath := filepath.Join(directory, name+".key")
	writePEM(t, certPath, "CERTIFICATE", certificateDER)
	writePEM(t, keyPath, "PRIVATE KEY", keyDER)
	return certPath, keyPath
}

func writePEM(t *testing.T, filePath, blockType string, bytes []byte) {
	t.Helper()
	encoded := pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: bytes})
	if err := os.WriteFile(filePath, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendPEM(t *testing.T, filePath, blockType string, bytes []byte) {
	t.Helper()
	file, err := os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err = file.Write(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: bytes})); err != nil {
		t.Fatal(err)
	}
}

func loadClientCertificate(t *testing.T, certFile, keyFile string) tls.Certificate {
	t.Helper()
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}
