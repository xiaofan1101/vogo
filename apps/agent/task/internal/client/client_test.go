package client

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vogo-task-agent/internal/config"
	"vogo-task-agent/internal/protocol"
)

func TestNewRequiresWSSMutualTLSAndAgentIdentity(t *testing.T) {
	directory := t.TempDir()
	caFile, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	cfg := config.Default().Server
	cfg.URL = "wss://scheduler.example.test"
	cfg.BearerToken = "secret"
	cfg.TLS = config.TLSConfig{CAFile: caFile, CertFile: certFile, KeyFile: keyFile, ServerName: "scheduler.example.test"}
	api, err := New(cfg, "tenant-a", "default", "machine-a", "agent-a")
	if err != nil {
		t.Fatal(err)
	}
	if api.transport == nil {
		t.Fatal("WebSocket transport was not created")
	}
	if cap(api.commands) != protocol.MaxControlCommands {
		t.Fatalf("control command queue capacity=%d want=%d", cap(api.commands), protocol.MaxControlCommands)
	}
	if _, err := New(cfg, "tenant-a", "default", "machine-a", "agent-b"); err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("client certificate must be bound to agent ID, got %v", err)
	}
	for name, mutate := range map[string]func(*config.ServerConfig){
		"plaintext URL": func(value *config.ServerConfig) { value.URL = "ws://scheduler.example.test" },
		"missing CA":    func(value *config.ServerConfig) { value.TLS.CAFile = "" },
		"missing cert":  func(value *config.ServerConfig) { value.TLS.CertFile = "" },
		"missing key":   func(value *config.ServerConfig) { value.TLS.KeyFile = "" },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := cfg
			mutate(&invalid)
			if _, err := New(invalid, "tenant-a", "default", "machine-a", "agent-a"); err == nil {
				t.Fatal("expected secure transport validation error")
			}
		})
	}
}

func TestServerTokenProviderReadsRotatedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := serverTokenProvider(config.ServerConfig{BearerTokenFile: path})
	if got, err := provider(); err != nil || got != "first" {
		t.Fatalf("first token: got=%q err=%v", got, err)
	}
	if err := os.WriteFile(path, []byte("second\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := provider(); err != nil || got != "second" {
		t.Fatalf("rotated token: got=%q err=%v", got, err)
	}
}

func TestDecodeStrictRejectsTrailingJSON(t *testing.T) {
	var output map[string]bool
	if err := decodeStrict([]byte(`{"accepted":true}{"unexpected":true}`), &output); err == nil {
		t.Fatal("expected trailing JSON to be rejected")
	}
}

func TestTaskAgentV1MessageTypeContract(t *testing.T) {
	want := map[string]string{
		"register": messageReportRegister, "heartbeat": messageReportHeartbeat, "poll": messageTaskPoll,
		"start": messageReportStart, "renew": messageReportRenew, "logs": messageLogAppend,
		"complete": messageReportComplete, "ack": messageControlAck, "command": messageControlCommand,
		"configuration": messageConfigGet, "diagnostic": messageDiagnosticReport,
	}
	expected := map[string]string{
		"register": "report.register", "heartbeat": "report.heartbeat", "poll": "task.poll",
		"start": "report.start", "renew": "report.renew", "logs": "log.append",
		"complete": "report.complete", "ack": "control.command.ack", "command": "control.command",
		"configuration": "config.get", "diagnostic": "diagnostic.report",
	}
	for operation, messageType := range want {
		if messageType != expected[operation] {
			t.Fatalf("%s message type: got=%q want=%q", operation, messageType, expected[operation])
		}
	}
}

func TestCommandsClosesWhenClientContextStops(t *testing.T) {
	directory := t.TempDir()
	caFile, certFile, keyFile := writeClientPKI(t, directory, "agent-a")
	cfg := config.Default().Server
	cfg.URL = "wss://127.0.0.1:1"
	cfg.BearerToken = "secret"
	cfg.TLS = config.TLSConfig{CAFile: caFile, CertFile: certFile, KeyFile: keyFile, ServerName: "localhost"}
	api, err := New(cfg, "tenant-a", "default", "machine-a", "agent-a")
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

func writeClientPKI(t *testing.T, directory, commonName string) (string, string, string) {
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
	caFile := filepath.Join(directory, "ca.crt")
	certFile := filepath.Join(directory, "client.crt")
	keyFile := filepath.Join(directory, "client.key")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	for path, value := range map[string][]byte{caFile: certPEM, certFile: certPEM, keyFile: keyPEM} {
		if err := os.WriteFile(path, value, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if strings.TrimSpace(string(certPEM)) == "" {
		t.Fatal("test certificate is empty")
	}
	return caFile, certFile, keyFile
}
