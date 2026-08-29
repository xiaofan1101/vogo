package transport

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	wsprotocol "vogo-agent-client/protocol"
)

func TestClientOpensPurposeSpecificMTLSChannelsWithoutCrossChannelBlocking(t *testing.T) {
	pki := newTestPKI(t)
	var (
		mu      sync.Mutex
		headers = make(map[string]http.Header)
	)
	logReceived := make(chan struct{})
	releaseLog := make(chan struct{})
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	handler := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		channel := strings.TrimPrefix(request.URL.Path, "/api/v1/agent/ws/")
		mu.Lock()
		headers[channel] = request.Header.Clone()
		mu.Unlock()
		connection, err := upgrader.Upgrade(response, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		for {
			var envelope wsprotocol.Envelope
			if err := connection.ReadJSON(&envelope); err != nil {
				return
			}
			if channel == string(wsprotocol.ChannelLog) {
				select {
				case <-logReceived:
				default:
					close(logReceived)
				}
				<-releaseLog
			}
			responseEnvelope := wsprotocol.Envelope{
				ID: envelope.ID, Type: envelope.Type + ".result", Payload: json.RawMessage(`{"ok":true}`),
			}
			if err := connection.WriteJSON(responseEnvelope); err != nil {
				return
			}
		}
	})
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{pki.serverCertificate},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pki.caPool,
		MinVersion:   tls.VersionTLS13,
	}
	server.StartTLS()
	defer server.Close()

	client, err := New(Config{
		URL: "wss" + strings.TrimPrefix(server.URL, "https"), TenantID: "tenant-a", Environment: "default",
		MachineID: "machine-a", AgentID: "agent-a", AgentType: "task",
		ProtocolVersion: wsprotocol.Version, Token: func() (string, error) { return "secret", nil },
		TLSConfig: &tls.Config{
			RootCAs: pki.caPool, Certificates: []tls.Certificate{pki.clientCertificate},
			ServerName: "localhost", MinVersion: tls.VersionTLS13,
		},
		ReconnectMin: 10 * time.Millisecond, ReconnectMax: 50 * time.Millisecond,
		PingInterval: time.Second, PongTimeout: 2 * time.Second,
		Jitter: func(delay time.Duration) time.Duration { return delay },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client.Start(ctx)

	logDone := make(chan error, 1)
	go func() {
		var response struct {
			OK bool `json:"ok"`
		}
		logDone <- client.Call(ctx, wsprotocol.ChannelLog, "logs", map[string]string{"data": "bulk"}, &response)
	}()
	select {
	case <-logReceived:
	case <-time.After(3 * time.Second):
		t.Fatal("log channel did not receive request")
	}

	controlCtx, controlCancel := context.WithTimeout(ctx, time.Second)
	defer controlCancel()
	var response struct {
		OK bool `json:"ok"`
	}
	if err := client.Call(controlCtx, wsprotocol.ChannelControl, "control.command.ack", map[string]string{"id": "command-a"}, &response); err != nil {
		t.Fatalf("control channel was blocked by log channel: %v", err)
	}
	if !response.OK {
		t.Fatal("control response was not decoded")
	}
	close(releaseLog)
	if err := <-logDone; err != nil {
		t.Fatal(err)
	}

	for _, channel := range wsprotocol.Channels {
		requestCtx, requestCancel := context.WithTimeout(ctx, time.Second)
		var output struct {
			OK bool `json:"ok"`
		}
		messageType := map[wsprotocol.Channel]string{
			wsprotocol.ChannelControl:    "control.command.ack",
			wsprotocol.ChannelTask:       "task.poll",
			wsprotocol.ChannelReport:     "report.heartbeat",
			wsprotocol.ChannelLog:        "log.append",
			wsprotocol.ChannelConfig:     "config.get",
			wsprotocol.ChannelDiagnostic: "diagnostic.report",
		}[channel]
		if err := client.Call(requestCtx, channel, messageType, struct{}{}, &output); err != nil {
			requestCancel()
			t.Fatalf("call %s: %v", channel, err)
		}
		requestCancel()
	}

	mu.Lock()
	defer mu.Unlock()
	for _, channel := range wsprotocol.Channels {
		header := headers[string(channel)]
		if header.Get("Authorization") != "Bearer secret" || header.Get("X-Agent-ID") != "agent-a" ||
			header.Get("X-Agent-Machine-ID") != "machine-a" || header.Get("X-Agent-Tenant-ID") != "tenant-a" ||
			header.Get("X-Agent-Type") != "task" || header.Get("X-Agent-Environment") != "default" || header.Get("X-Agent-Protocol-Version") != "1" {
			t.Fatalf("channel %s headers: %#v", channel, header)
		}
	}
}

func TestBoundedReconnectJitter(t *testing.T) {
	const delay = time.Second
	for range 100 {
		actual := boundedJitter(delay)
		if actual < delay/2 || actual > delay {
			t.Fatalf("jitter out of bounds: %s", actual)
		}
	}
}

func TestDefaultControlQueueCoversMaximumTaskCommandBurst(t *testing.T) {
	if got := defaultQueueSize(wsprotocol.ChannelControl); got < 1001 {
		t.Fatalf("default control queue=%d cannot buffer 1000 cancellations plus drain/resume", got)
	}
}

func TestCertificateIdentityMatchesTenantBoundSPIFFEAgent(t *testing.T) {
	certificate := &x509.Certificate{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/environment/default/machine/machine-a/agent/task/agent-a"}}}
	if !certificateMatchesAgent(certificate, "tenant-a", "default", "machine-a", "task", "agent-a") {
		t.Fatalf("expected tenant-bound certificate identity to match: %#v", certificate)
	}
	rejected := []*x509.Certificate{
		{Subject: pkix.Name{CommonName: "agent-a"}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/agent/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/agent/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/agent/other/agent-a"}}},
		{Subject: pkix.Name{CommonName: "agent-a-prefix"}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/agent/agent-a-prefix"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "attacker", Path: "/agent/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "https", Host: "vogo", Path: "/agent/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant//agent/task/agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/agent//agent-a"}}},
		{URIs: []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/agent/task/agent-a/extra"}}},
	}
	for _, certificate := range rejected {
		if certificateMatchesAgent(certificate, "tenant-a", "default", "machine-a", "task", "agent-a") {
			t.Fatalf("certificate prefix or malformed SPIFFE identity was accepted: %#v", certificate)
		}
	}
}

func TestNewRequiresWSSAndMutualTLS(t *testing.T) {
	validTLS := &tls.Config{
		RootCAs: x509.NewCertPool(), Certificates: []tls.Certificate{{Certificate: [][]byte{{1}}}}, MinVersion: tls.VersionTLS13,
	}
	base := Config{
		URL: "wss://scheduler.example.test", TenantID: "tenant-a", Environment: "default", MachineID: "machine-a",
		AgentID: "agent-a", AgentType: "task", ProtocolVersion: "1",
		Token: func() (string, error) { return "token", nil }, TLSConfig: validTLS,
	}
	for name, mutate := range map[string]func(*Config){
		"plaintext": func(config *Config) { config.URL = "ws://scheduler.example.test" },
		"root CA":   func(config *Config) { config.TLSConfig = &tls.Config{Certificates: validTLS.Certificates} },
		"client cert": func(config *Config) {
			config.TLSConfig = &tls.Config{RootCAs: validTLS.RootCAs}
		},
	} {
		t.Run(name, func(t *testing.T) {
			config := base
			mutate(&config)
			if _, err := New(config); err == nil {
				t.Fatal("expected invalid secure transport configuration")
			}
		})
	}
}

func TestNewRejectsAgentIDOutsideServerHeaderContract(t *testing.T) {
	validTLS := &tls.Config{
		RootCAs: x509.NewCertPool(), Certificates: []tls.Certificate{{Certificate: [][]byte{{1}}}}, MinVersion: tls.VersionTLS13,
	}
	for _, agentID := range []string{"", "任务Agent", "agent one", strings.Repeat("a", 129)} {
		_, err := New(Config{
			URL: "wss://scheduler.example.test", TenantID: "tenant-a", Environment: "default", MachineID: "machine-a",
			AgentID: agentID, AgentType: "task", ProtocolVersion: "1",
			Token: func() (string, error) { return "token", nil }, TLSConfig: validTLS,
		})
		if err == nil || !strings.Contains(err.Error(), "Agent ID") {
			t.Fatalf("invalid Agent ID %q reached TLS setup: %v", agentID, err)
		}
	}
	boundaryID := strings.Repeat("a", 128)
	pki := newTestPKIForAgent(t, boundaryID)
	if _, err := New(Config{
		URL: "wss://scheduler.example.test", TenantID: "tenant-a", Environment: "default", MachineID: "machine-a",
		AgentID: boundaryID, AgentType: "task", ProtocolVersion: "1",
		Token: func() (string, error) { return "token", nil },
		TLSConfig: &tls.Config{
			RootCAs: pki.caPool, Certificates: []tls.Certificate{pki.clientCertificate}, MinVersion: tls.VersionTLS13,
		},
	}); err != nil {
		t.Fatalf("128-byte Agent ID rejected by client config: %v", err)
	}
}

func TestLogReconnectDoesNotStopControlChannel(t *testing.T) {
	pki := newTestPKI(t)
	var logConnections atomic.Int32
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	handler := http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		channel := strings.TrimPrefix(request.URL.Path, "/api/v1/agent/ws/")
		connection, err := upgrader.Upgrade(response, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		firstLogConnection := channel == string(wsprotocol.ChannelLog) && logConnections.Add(1) == 1
		for {
			var envelope wsprotocol.Envelope
			if err := connection.ReadJSON(&envelope); err != nil {
				return
			}
			if firstLogConnection {
				return
			}
			if err := connection.WriteJSON(wsprotocol.Envelope{
				ID: envelope.ID, Type: envelope.Type + ".result", Payload: json.RawMessage(`{"ok":true}`),
			}); err != nil {
				return
			}
		}
	})
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{pki.serverCertificate}, ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs: pki.caPool, MinVersion: tls.VersionTLS13,
	}
	server.StartTLS()
	defer server.Close()
	client, err := New(Config{
		URL: "wss" + strings.TrimPrefix(server.URL, "https"), TenantID: "tenant-a", Environment: "default",
		MachineID: "machine-a", AgentID: "agent-a", AgentType: "task",
		ProtocolVersion: wsprotocol.Version, Token: func() (string, error) { return "secret", nil },
		TLSConfig: &tls.Config{
			RootCAs: pki.caPool, Certificates: []tls.Certificate{pki.clientCertificate}, ServerName: "localhost", MinVersion: tls.VersionTLS13,
		},
		ReconnectMin: 10 * time.Millisecond, ReconnectMax: 20 * time.Millisecond,
		PingInterval: time.Second, PongTimeout: 2 * time.Second,
		Jitter: func(delay time.Duration) time.Duration { return delay },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client.Start(ctx)
	failedCtx, failedCancel := context.WithTimeout(ctx, 2*time.Second)
	err = client.Call(failedCtx, wsprotocol.ChannelLog, "log.append", struct{}{}, nil)
	failedCancel()
	if err == nil {
		t.Fatal("first log request should observe the isolated disconnect")
	}
	controlCtx, controlCancel := context.WithTimeout(ctx, time.Second)
	var controlResponse struct {
		OK bool `json:"ok"`
	}
	if err = client.Call(controlCtx, wsprotocol.ChannelControl, "control.command.ack", struct{}{}, &controlResponse); err != nil {
		controlCancel()
		t.Fatalf("control channel stopped after log disconnect: %v", err)
	}
	controlCancel()
	if !controlResponse.OK {
		t.Fatal("control response missing after log disconnect")
	}
	retryCtx, retryCancel := context.WithTimeout(ctx, 2*time.Second)
	defer retryCancel()
	var logResponse struct {
		OK bool `json:"ok"`
	}
	if err = client.Call(retryCtx, wsprotocol.ChannelLog, "log.append", struct{}{}, &logResponse); err != nil {
		t.Fatalf("log channel did not reconnect independently: %v", err)
	}
	if !logResponse.OK || logConnections.Load() < 2 {
		t.Fatalf("log reconnect was not observed: response=%#v connections=%d", logResponse, logConnections.Load())
	}
}

func TestReconnectRotatesEveryPurposeSpecificChannel(t *testing.T) {
	pki := newTestPKI(t)
	counts := make([]atomic.Int32, len(wsprotocol.Channels))
	index := make(map[string]int, len(wsprotocol.Channels))
	for position, channel := range wsprotocol.Channels {
		index[string(channel)] = position
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		channel := strings.TrimPrefix(request.URL.Path, "/api/v1/agent/ws/")
		position, ok := index[channel]
		if !ok {
			http.NotFound(response, request)
			return
		}
		connection, err := upgrader.Upgrade(response, request, nil)
		if err != nil {
			return
		}
		counts[position].Add(1)
		defer connection.Close()
		for {
			if _, _, err = connection.NextReader(); err != nil {
				return
			}
		}
	}))
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{pki.serverCertificate}, ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs: pki.caPool, MinVersion: tls.VersionTLS13,
	}
	server.StartTLS()
	defer server.Close()
	client, err := New(Config{
		URL: "wss" + strings.TrimPrefix(server.URL, "https"), TenantID: "tenant-a", Environment: "default",
		MachineID: "machine-a", AgentID: "agent-a", AgentType: "task", ProtocolVersion: wsprotocol.Version,
		Token: func() (string, error) { return "secret", nil },
		TLSConfig: &tls.Config{
			RootCAs: pki.caPool, Certificates: []tls.Certificate{pki.clientCertificate}, ServerName: "localhost", MinVersion: tls.VersionTLS13,
		},
		ReconnectMin: 5 * time.Millisecond, ReconnectMax: 20 * time.Millisecond,
		PingInterval: time.Second, PongTimeout: 2 * time.Second,
		Jitter: func(delay time.Duration) time.Duration { return delay },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client.Start(ctx)
	waitForConnections := func(want int32) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			ready := true
			for position := range counts {
				if counts[position].Load() < want {
					ready = false
					break
				}
			}
			if ready {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("not all six channels reached connection generation %d: %#v", want, counts)
	}
	waitForConnections(1)
	client.Reconnect()
	waitForConnections(2)
}

func TestStatsReportsActualBufferedAndPendingQueueDepth(t *testing.T) {
	pki := newTestPKI(t)
	client, err := New(Config{
		URL: "wss://scheduler.example.test", TenantID: "tenant-a", Environment: "default",
		MachineID: "machine-a", AgentID: "agent-a", AgentType: "task", ProtocolVersion: wsprotocol.Version,
		Token:     func() (string, error) { return "secret", nil },
		TLSConfig: &tls.Config{RootCAs: pki.caPool, Certificates: []tls.Certificate{pki.clientCertificate}, MinVersion: tls.VersionTLS13},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.states[wsprotocol.ChannelControl].pushes <- wsprotocol.Envelope{ID: "push-a", Type: "control.command"}
	client.states[wsprotocol.ChannelTask].outgoing <- outbound{}
	client.states[wsprotocol.ChannelReport].pending.Store(2)
	if got := client.Stats().QueueDepth; got != 4 {
		t.Fatalf("queue depth=%d want=4 buffered or pending messages", got)
	}
}

func TestProtocolDecodeFailureUsesInjectedStructuredLogger(t *testing.T) {
	pki := newTestPKI(t)
	logger := &testLogger{}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		connection, err := upgrader.Upgrade(response, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		_ = connection.WriteMessage(websocket.TextMessage, []byte(`{"id":"envelope-a","type":"control.command","payload":`))
		time.Sleep(20 * time.Millisecond)
	}))
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{pki.serverCertificate}, ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs: pki.caPool, MinVersion: tls.VersionTLS13,
	}
	server.StartTLS()
	defer server.Close()
	client, err := New(Config{
		URL: "wss" + strings.TrimPrefix(server.URL, "https"), TenantID: "tenant-a", Environment: "default",
		MachineID: "machine-a", AgentID: "agent-a", AgentType: "task", ProtocolVersion: wsprotocol.Version,
		Token: func() (string, error) { return "secret", nil }, Logger: logger,
		TLSConfig: &tls.Config{
			RootCAs: pki.caPool, Certificates: []tls.Certificate{pki.clientCertificate}, ServerName: "localhost", MinVersion: tls.VersionTLS13,
		},
		ReconnectMin: 10 * time.Millisecond, ReconnectMax: 20 * time.Millisecond,
		PingInterval: time.Second, PongTimeout: 2 * time.Second,
		Jitter: func(delay time.Duration) time.Duration { return delay },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(logger.String(), "decode websocket envelope") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("protocol parse error did not reach injected logger: %s", logger.String())
}

type testLogger struct {
	mu     sync.Mutex
	output strings.Builder
}

func (l *testLogger) Debug(message string, fields ...any) { l.write(message, fields...) }
func (l *testLogger) Info(message string, fields ...any)  { l.write(message, fields...) }
func (l *testLogger) Warn(message string, fields ...any)  { l.write(message, fields...) }
func (l *testLogger) Error(message string, fields ...any) { l.write(message, fields...) }

func (l *testLogger) write(message string, fields ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.output.WriteString(message)
	for _, field := range fields {
		l.output.WriteByte(' ')
		l.output.WriteString(fmt.Sprint(field))
	}
	l.output.WriteByte('\n')
}

func (l *testLogger) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.output.String()
}

type testPKI struct {
	caPool            *x509.CertPool
	serverCertificate tls.Certificate
	clientCertificate tls.Certificate
}

func newTestPKI(t *testing.T) testPKI {
	return newTestPKIForAgent(t, "agent-a")
}

func newTestPKIForAgent(t *testing.T, agentID string) testPKI {
	t.Helper()
	caKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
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
	issue := func(serial int64, commonName string, server bool) tls.Certificate {
		key, keyErr := rsa.GenerateKey(rand.Reader, 2048)
		if keyErr != nil {
			t.Fatal(keyErr)
		}
		template := &x509.Certificate{
			SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: commonName},
			NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		}
		if server {
			template.DNSNames = []string{"localhost"}
			template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		} else {
			template.URIs = []*url.URL{{Scheme: "spiffe", Host: "vogo", Path: "/tenant/tenant-a/environment/default/machine/machine-a/agent/task/" + commonName}}
		}
		raw, createErr := x509.CreateCertificate(rand.Reader, template, caCertificate, &key.PublicKey, caKey)
		if createErr != nil {
			t.Fatal(createErr)
		}
		certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
		keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
		certificate, loadErr := tls.X509KeyPair(certPEM, keyPEM)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		return certificate
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCertificate)
	return testPKI{caPool: pool, serverCertificate: issue(2, "localhost", true), clientCertificate: issue(3, agentID, false)}
}
