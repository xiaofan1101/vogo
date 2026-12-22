package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"vogo-agent-client/config"
	"vogo-agent-client/identity"
	"vogo-agent-client/protocol"
	"vogo-agent-client/transport"
)

func testAgent(id string) identity.Agent {
	return identity.Agent{TenantID: "tenant-a", Environment: "default", MachineID: "machine-a", Type: "task", ID: id}
}

func TestNewRequiresWSSMutualTLSAndAgentIdentity(t *testing.T) {
	directory := t.TempDir()
	caPEM, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	cfg := config.DefaultServer()
	cfg.URL = "wss://scheduler.example.test"
	cfg.BearerToken = "secret"
	cfg.TLS = config.TLSConfig{CAPEM: caPEM, CertFile: certFile, KeyFile: keyFile, ServerName: "scheduler.example.test"}
	api, err := New(cfg, testAgent("agent-a"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if api.transport == nil {
		t.Fatal("WebSocket transport was not created")
	}
	if cap(api.commands) != protocol.MaxControlCommands {
		t.Fatalf("control command queue capacity=%d want=%d", cap(api.commands), protocol.MaxControlCommands)
	}
	if _, err := New(cfg, testAgent("agent-b"), nil); err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("client certificate must be bound to agent ID, got %v", err)
	}
	for name, mutate := range map[string]func(*config.ServerConfig){
		"plaintext URL": func(value *config.ServerConfig) { value.URL = "ws://scheduler.example.test" },
		"missing CA":    func(value *config.ServerConfig) { value.TLS.CAPEM = nil },
		"missing cert":  func(value *config.ServerConfig) { value.TLS.CertFile = "" },
		"missing key":   func(value *config.ServerConfig) { value.TLS.KeyFile = "" },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := cfg
			mutate(&invalid)
			if _, err := New(invalid, testAgent("agent-a"), nil); err == nil {
				t.Fatal("expected secure transport validation error")
			}
		})
	}
}

func TestRequestMessageTypesAreNotMistakenForResponses(t *testing.T) {
	requests := []string{
		protocol.MessageCommandAck, protocol.MessageConfigGet, protocol.MessageDiagnosticReport,
		protocol.MessageProfileChunk, protocol.MessageProfileFinish,
	}
	for _, messageType := range requests {
		if transport.IsResponseType(messageType) {
			t.Fatalf("request type %q ends with the response suffix, so the transport refuses to send it", messageType)
		}
	}
}

func TestCommandsClosesWhenClientContextStops(t *testing.T) {
	directory := t.TempDir()
	caPEM, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	cfg := config.DefaultServer()
	cfg.URL = "wss://127.0.0.1:1"
	cfg.BearerToken = "secret"
	cfg.TLS = config.TLSConfig{CAPEM: caPEM, CertFile: certFile, KeyFile: keyFile, ServerName: "localhost"}
	api, err := New(cfg, testAgent("agent-a"), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	api.Start(ctx)
	commands := api.Commands()
	cancel()
	select {
	case _, open := <-commands:
		if open {
			t.Fatal("command stream must close on shutdown")
		}
	case <-time.After(time.Second):
		t.Fatal("command mapper leaked after shutdown")
	}
}

func TestTLSClientCertificateReloadsRotatedCredentialFromDisk(t *testing.T) {
	directory := t.TempDir()
	caPEM, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	configuration := config.TLSConfig{CAPEM: caPEM, CertFile: certFile, KeyFile: keyFile}
	tlsConfig, err := buildTLSConfig(configuration)
	if err != nil {
		t.Fatal(err)
	}
	first, err := tlsConfig.GetClientCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _ = writeClientPKI(t, directory, "agent-a")
	second, err := tlsConfig.GetClientCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Certificate) == 0 || len(second.Certificate) == 0 || bytes.Equal(first.Certificate[0], second.Certificate[0]) {
		t.Fatal("TLS callback kept serving the startup certificate after the credential files rotated")
	}
}

func TestCredentialRenewalLoopReconnectsWithoutRestart(t *testing.T) {
	var renewed atomic.Int32
	reconnected := make(chan struct{}, 1)
	api := &Client{
		logger: &captureLogger{}, renewalRetry: time.Millisecond,
		nextRenewalDelay: func(time.Time) (time.Duration, error) {
			if renewed.Load() == 0 {
				return 0, nil
			}
			return time.Hour, nil
		},
		renewCredentials: func(context.Context) error {
			renewed.Add(1)
			return nil
		},
		reconnect: func() { reconnected <- struct{}{} },
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go api.credentialRenewalLoop(ctx)
	select {
	case <-reconnected:
	case <-time.After(time.Second):
		t.Fatal("credential renewal did not trigger a live six-channel reconnect")
	}
	if renewed.Load() != 1 {
		t.Fatalf("renew calls=%d want=1", renewed.Load())
	}
}

func TestInvalidControlEnvelopeIsLoggedWithoutPayloadAndBecomesFailureCommand(t *testing.T) {
	logger := &captureLogger{}
	api := &Client{logger: logger}
	const secret = "secret-must-not-appear"
	command := api.decodeControlEnvelope(protocol.Envelope{
		ID: "envelope-a", Type: protocol.MessageCommand,
		Payload: []byte(`{"id":"command-a","type":123,"reason":"` + secret + `"}`),
	})
	if command.ID != "command-a" || command.ValidationError == "" {
		t.Fatalf("invalid control payload did not become an ACK-able failure command: %#v", command)
	}
	if !strings.Contains(logger.String(), "decode control command") {
		t.Fatalf("invalid control payload was not logged: %s", logger.String())
	}
	if strings.Contains(logger.String(), secret) {
		t.Fatalf("control payload secret leaked into logs: %s", logger.String())
	}
}

func TestProfileCommandsMustNameAKnownTypeAndAValidWindow(t *testing.T) {
	api := &Client{logger: &captureLogger{}}
	decode := func(payload string) protocol.Command {
		return api.decodeControlEnvelope(protocol.Envelope{ID: "envelope-a", Type: protocol.MessageCommand, Payload: []byte(payload)})
	}
	valid := decode(`{"id":"profile:1","type":"profile","profileTypes":["cpu","heap"],"seconds":30}`)
	if valid.ValidationError != "" || len(valid.ProfileTypes) != 2 || valid.Seconds != 30 {
		t.Fatalf("valid profile command = %#v", valid)
	}
	if snapshot := decode(`{"id":"profile:2","type":"profile","profileTypes":["heap"]}`); snapshot.ValidationError != "" {
		t.Fatalf("heap snapshot without seconds must be valid: %#v", snapshot)
	}
	for _, payload := range []string{
		`{"id":"profile:3","type":"profile","profileTypes":["trace"],"seconds":30}`,
		`{"id":"profile:4","type":"profile","profileTypes":["cpu"],"seconds":4}`,
		`{"id":"profile:5","type":"profile","profileTypes":["block"],"seconds":121}`,
		`{"id":"profile:6","type":"profile","profileTypes":["goroutine"],"seconds":30}`,
		`{"id":"profile:7","type":"profile","profileTypes":[]}`,
	} {
		if command := decode(payload); command.ValidationError == "" {
			t.Fatalf("invalid profile command accepted: %s", payload)
		}
	}
}

type captureLogger struct{ output bytes.Buffer }

func (l *captureLogger) Debug(message string, fields ...any) { l.write(message, fields...) }
func (l *captureLogger) Info(message string, fields ...any)  { l.write(message, fields...) }
func (l *captureLogger) Warn(message string, fields ...any)  { l.write(message, fields...) }
func (l *captureLogger) Error(message string, fields ...any) { l.write(message, fields...) }
func (l *captureLogger) write(message string, fields ...any) {
	l.output.WriteString(message)
	for _, field := range fields {
		l.output.WriteString(" ")
		l.output.WriteString(strings.TrimSpace(fmt.Sprint(field)))
	}
}
func (l *captureLogger) String() string { return l.output.String() }

func writeClientPKI(t *testing.T, directory, commonName string) ([]byte, string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: commonName},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage:    x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs:        []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/environment/default/machine/machine-a/agent/task/" + commonName}},
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certFile := filepath.Join(directory, "client.crt")
	keyFile := filepath.Join(directory, "client.key")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	for path, value := range map[string][]byte{certFile: certPEM, keyFile: keyPEM} {
		if err := os.WriteFile(path, value, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if strings.TrimSpace(string(certPEM)) == "" {
		t.Fatal("test certificate is empty")
	}
	return certPEM, certFile, keyFile
}
