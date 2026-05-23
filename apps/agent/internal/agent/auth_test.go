package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadConfigFromFileReadsAgentConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := []byte(`
agent:
  id: agent-a
  serverUrl: ws://server.example.com/api/v1/data-integration/agent/ws
  enrollUrl: http://server.example.com/api/v1/data-integration/agent/enroll
  enrollToken: enroll-token-a
  credentialDir: /tmp/vogo-agent-credentials
  hostname: worker-a
  capabilities:
    - kafka
    - s3
  slots: 8
`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	config, err := LoadConfigFromFile(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if config.AgentId != "agent-a" || config.ServerURL != "ws://server.example.com/api/v1/data-integration/agent/ws" {
		t.Fatalf("unexpected config identity: %#v", config)
	}
	if config.EnrollURL != "http://server.example.com/api/v1/data-integration/agent/enroll" || config.EnrollToken != "enroll-token-a" {
		t.Fatalf("unexpected enroll config: %#v", config)
	}
	if config.CredentialDir != "/tmp/vogo-agent-credentials" || config.Hostname != "worker-a" {
		t.Fatalf("unexpected credential config: %#v", config)
	}
	if config.Slots != 8 || len(config.Capabilities) != 2 || config.Capabilities[0] != "kafka" || config.Capabilities[1] != "s3" {
		t.Fatalf("unexpected config capacity: %#v", config)
	}
}

func TestCredentialManagerEnrollsAndPersistsCertificate(t *testing.T) {
	dir := t.TempDir()
	_, cert, err := generateSelfSignedTestCredential()
	if err != nil {
		t.Fatalf("generate server credential: %v", err)
	}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var req EnrollRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode enroll request: %v", err)
		}
		if req.AgentId != "agent-a" || req.EnrollToken != "enroll-token-a" || req.CsrPem == "" {
			t.Fatalf("unexpected enroll request: %#v", req)
		}
		body := encodeJSON(t, EnrollResponse{
			AgentId:          "agent-a",
			CertificatePem:   string(pemEncodeCertificate(cert.Raw)),
			CaCertificatePem: string(pemEncodeCertificate(cert.Raw)),
			Fingerprint:      certificateFingerprint(cert),
			DispatchAllowed:  true,
		})
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}

	manager := NewCredentialManager(Config{
		AgentId:       "agent-a",
		EnrollURL:     "http://server.example.com/api/v1/data-integration/agent/enroll",
		EnrollToken:   "enroll-token-a",
		CredentialDir: dir,
		Hostname:      "worker-a",
		Capabilities:  []string{"kafka"},
	}, client)

	credential, err := manager.LoadOrEnroll(context.Background())
	if err != nil {
		t.Fatalf("load or enroll credential: %v", err)
	}
	if credential.Fingerprint != certificateFingerprint(cert) {
		t.Fatalf("unexpected credential fingerprint: %#v", credential)
	}
	for _, file := range []string{"client.crt", "client.key", "ca.crt"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			t.Fatalf("expected persisted %s: %v", file, err)
		}
	}
}

func TestBuildAuthHeadersSignsAgentRequestWithCertificateKey(t *testing.T) {
	key, cert, err := generateSelfSignedTestCredential()
	if err != nil {
		t.Fatalf("generate credential: %v", err)
	}
	config := Config{
		AgentId:   "agent-a",
		ServerURL: "ws://server.example.com/api/v1/data-integration/agent/ws",
	}
	credential := &Credential{PrivateKey: key, Certificate: cert, Fingerprint: certificateFingerprint(cert)}
	now := time.Unix(1_779_500_000, 0)

	headers, err := BuildAuthHeaders(config, credential, now, "nonce-a")
	if err != nil {
		t.Fatalf("build headers: %v", err)
	}

	assertHeader(t, headers, "X-Agent-Id", "agent-a")
	assertHeader(t, headers, "X-Agent-Timestamp", "1779500000")
	assertHeader(t, headers, "X-Agent-Nonce", "nonce-a")
	assertHeader(t, headers, "X-Agent-Certificate-Fingerprint", credential.Fingerprint)
	if headers.Get("X-Agent-Signature") == "" {
		t.Fatalf("signature header should be set: %#v", headers)
	}
	if headers.Get("X-Agent-Token") != "" {
		t.Fatalf("shared token header should not be used: %#v", headers)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func encodeJSON(t *testing.T, data any) string {
	t.Helper()
	var builder strings.Builder
	if err := json.NewEncoder(&builder).Encode(data); err != nil {
		t.Fatalf("encode response: %v", err)
	}
	return builder.String()
}

func assertHeader(t *testing.T, headers http.Header, key, want string) {
	t.Helper()
	if got := headers.Get(key); got != want {
		t.Fatalf("header %s = %q, want %q", key, got, want)
	}
}
