package client

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	clientconfig "vogo-agent-client/config"
	"vogo-agent-client/identity"
	"vogo-agent-client/transport"
	"vogo-task-agent/internal/protocol"
)

func TestRequestMessageTypesAreNotMistakenForResponses(t *testing.T) {
	for _, messageType := range []string{
		messageReportRegister, messageReportHeartbeat, messageTaskPoll, messageReportStart, messageReportRenew,
		messageLogAppend, messageReportComplete,
	} {
		if transport.IsResponseType(messageType) {
			t.Fatalf("request type %q ends with the response suffix, so the transport refuses to send it", messageType)
		}
	}
}

// 等任务的长轮询一直挂着，空闲的 Agent 也不例外；算进队列深度的话，空闲的 Agent 看起来总有积压。
// 真的在等发送或等应答的消息照样要算。
func TestQueueDepthLeavesOutTheIdleLongPoll(t *testing.T) {
	client := newUnreachableClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	client.Start(ctx)
	var calls sync.WaitGroup
	t.Cleanup(func() { cancel(); calls.Wait() })

	calls.Go(func() { _, _ = client.Pull(ctx, protocol.PullRequest{}) })
	waitFor(t, func() bool { return client.Client.TransportStats().QueueDepth == 1 })
	if depth := client.TransportStats().QueueDepth; depth != 0 {
		t.Fatalf("queue depth of an idle Agent = %d, want 0", depth)
	}

	calls.Go(func() { _, _ = client.Heartbeat(ctx, protocol.HeartbeatRequest{}) })
	waitFor(t, func() bool { return client.Client.TransportStats().QueueDepth == 2 })
	if depth := client.TransportStats().QueueDepth; depth != 1 {
		t.Fatalf("queue depth with one unsent heartbeat = %d, want 1", depth)
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition was not met in time")
		}
		time.Sleep(time.Millisecond)
	}
}

// newUnreachableClient 返回连不上 Server 的客户端：消息都停在本地，数量是确定的。
func newUnreachableClient(t *testing.T) *Client {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	name, err := url.Parse("spiffe://vogo/tenant/tenant-a/environment/default/machine/machine-a/agent/task/agent-a")
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), URIs: []*url.URL{name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	directory := t.TempDir()
	certFile, keyFile := filepath.Join(directory, "agent.crt"), filepath.Join(directory, "agent.key")
	for file, content := range map[string][]byte{certFile: certificate, keyFile: pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})} {
		if err = os.WriteFile(file, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := clientconfig.ServerConfig{URL: "wss://127.0.0.1:1", ReconnectMin: time.Hour, ReconnectMax: time.Hour, PingInterval: time.Second,
		PongTimeout: 2 * time.Second, WriteTimeout: time.Second, MaxMessageBytes: 1 << 20}
	cfg.TLS.CAPEM, cfg.TLS.CertFile, cfg.TLS.KeyFile = certificate, certFile, keyFile
	client, err := New(cfg, identity.Agent{ID: "agent-a", MachineID: "machine-a", TenantID: "tenant-a", Environment: "default", Type: "task"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return client
}
