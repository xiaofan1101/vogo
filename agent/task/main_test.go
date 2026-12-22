package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	clientconfig "vogo-agent-client/config"
	"vogo-task-agent/internal/config"
)

func TestHealthCheckValidatesCredentialsAndWritableDataDirectory(t *testing.T) {
	cfg := validHealthCheckConfig(t)
	cfg.Server.BearerToken = "test-token"
	cfg.Agent.TenantID = "tenant-a"
	cfg.Agent.MachineID = "machine-a"
	cfg.Agent.ID = "agent-a"
	cfg.Agent.Environment = "default"
	cfg.Paths = config.NewPaths(t.TempDir())
	cfg.Handlers.Enabled = []string{"http"}
	if err := healthCheck(cfg); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(cfg.Paths.Workspace); err != nil || !info.IsDir() {
		t.Fatalf("health check did not create the workspace: info=%v err=%v", info, err)
	}
}

func TestHealthCheckRejectsMissingEnabledRuntime(t *testing.T) {
	cfg := validHealthCheckConfig(t)
	cfg.Server.BearerToken = "test-token"
	cfg.Agent.TenantID = "tenant-a"
	cfg.Agent.MachineID = "machine-a"
	cfg.Agent.ID = "agent-a"
	cfg.Paths = config.NewPaths(t.TempDir())
	cfg.Handlers.Enabled = []string{"python"}
	cfg.Scripts.Python.Interpreter = filepath.Join(t.TempDir(), "python3")
	if err := healthCheck(cfg); err == nil {
		t.Fatal("health check must reject an enabled Python handler whose interpreter is missing")
	}
}

func validHealthCheckConfig(t *testing.T) config.Config {
	t.Helper()
	directory := t.TempDir()
	caFile, certFile, keyFile := writeHealthCheckPKI(t, directory)
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Server.URL = "wss://scheduler.example.test"
	cfg.Server.BearerTokenFile = filepath.Join(directory, "bearer-token")
	cfg.Server.TLS = clientconfig.TLSConfig{CAPEM: caPEM, CertFile: certFile, KeyFile: keyFile, ServerName: "scheduler.example.test"}
	return cfg
}

func writeHealthCheckPKI(t *testing.T, directory string) (string, string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "agent-a"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage:    x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs:        []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/environment/default/machine/machine-a/agent/task/agent-a"}},
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
	privateKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	caFile := filepath.Join(directory, "ca.crt")
	certFile := filepath.Join(directory, "client.crt")
	keyFile := filepath.Join(directory, "client.key")
	for path, value := range map[string][]byte{caFile: certificate, certFile: certificate, keyFile: privateKey} {
		if err := os.WriteFile(path, value, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return caFile, certFile, keyFile
}
