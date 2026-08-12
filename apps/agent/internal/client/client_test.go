package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vogo-agent/internal/config"
	"vogo-agent/internal/protocol"
)

func TestClientUsesBearerTLSAndProtocolHeaders(t *testing.T) {
	var seen bool
	handler := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/job/v1/agent/register" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Fatalf("missing bearer header: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-Agent-Protocol-Version") != protocol.Version {
			t.Fatalf("missing protocol header")
		}
		if r.Header.Get("X-Request-Id") == "" || r.Header.Get("Idempotency-Key") == "" {
			t.Fatalf("missing request identity headers: %#v", r.Header)
		}
		seen = true
		raw, _ := json.Marshal(protocol.RegisterResponse{Accepted: true})
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(bytes.NewReader(raw)), Header: make(http.Header)}, nil
	})

	dir := t.TempDir()
	caPath := filepath.Join(dir, "ca.crt")
	certDER := selfSignedCertificate(t)
	if err := os.WriteFile(caPath, pemCertificate(certDER), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Server.URL = "https://scheduler.example.test"
	cfg.Server.BearerToken = "secret"
	cfg.Server.TLS.CAFile = caPath
	api, err := New(cfg.Server)
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := api.httpClient.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig.RootCAs == nil {
		t.Fatal("configured CA was not loaded into TLS transport")
	}
	api.httpClient.Transport = handler
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := api.Register(ctx, protocol.RegisterRequest{AgentID: "agent-a"}); err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatal("server did not receive register request")
	}
}

func TestClientRejectsSuccessWithTrailingJSON(t *testing.T) {
	cfg := config.Default().Server
	cfg.URL = "https://scheduler.example.test"
	cfg.BearerToken = "secret"
	api, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	api.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(`{"accepted":true}{"unexpected":true}`)), Header: make(http.Header)}, nil
	})
	if _, err := api.Register(context.Background(), protocol.RegisterRequest{AgentID: "agent-a"}); err == nil {
		t.Fatal("expected trailing JSON to be rejected")
	}
}

func TestClientDecodesGoFrameResponseEnvelope(t *testing.T) {
	cfg := config.Default().Server
	cfg.URL = "https://scheduler.example.test"
	cfg.BearerToken = "secret"
	api, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	api.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		body := `{"code":0,"message":"success","data":{"accepted":true,"leaseTTLSeconds":30,"maxLogChunkBytes":65536}}`
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	response, err := api.Register(context.Background(), protocol.RegisterRequest{AgentID: "agent-a"})
	if err != nil {
		t.Fatal(err)
	}
	if !response.Accepted || response.LeaseTTLSeconds != 30 || response.MaxLogChunkBytes != protocol.MaxLogChunkBytes {
		t.Fatalf("unexpected wrapped response: %#v", response)
	}
}

func TestClientRejectsGoFrameApplicationErrorForMutation(t *testing.T) {
	cfg := config.Default().Server
	cfg.URL = "https://scheduler.example.test"
	cfg.BearerToken = "secret"
	api, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	api.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		body := `{"code":30001,"message":"stale lease","data":null}`
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	err = api.Complete(context.Background(), protocol.CompleteRequest{AttemptID: "attempt-a", LeaseToken: "42"})
	if err == nil || !strings.Contains(err.Error(), "stale lease") {
		t.Fatalf("expected GoFrame application error, got %v", err)
	}
}

func TestClientClassifiesOnlyNonRetryableHTTPFailuresAsPermanent(t *testing.T) {
	for _, testCase := range []struct {
		statusCode int
		permanent  bool
	}{
		{statusCode: http.StatusBadRequest, permanent: true},
		{statusCode: http.StatusUnauthorized, permanent: false},
		{statusCode: http.StatusForbidden, permanent: false},
		{statusCode: http.StatusRequestTimeout, permanent: false},
		{statusCode: http.StatusTooManyRequests, permanent: false},
		{statusCode: http.StatusServiceUnavailable, permanent: false},
	} {
		cfg := config.Default().Server
		cfg.URL = "https://scheduler.example.test"
		cfg.BearerToken = "secret"
		api, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		api.httpClient.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: testCase.statusCode,
				Status:     http.StatusText(testCase.statusCode),
				Body:       io.NopCloser(strings.NewReader("rejected")),
				Header:     make(http.Header),
			}, nil
		})
		err = api.Complete(context.Background(), protocol.CompleteRequest{})
		var classified interface{ Permanent() bool }
		if !errors.As(err, &classified) || classified.Permanent() != testCase.permanent {
			t.Fatalf("status %d permanent classification: err=%v", testCase.statusCode, err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func selfSignedCertificate(t *testing.T) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "scheduler.example.test"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func pemCertificate(raw []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
}
