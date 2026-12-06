package agentmanager

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vogo/internal/security/envelope"
	systemconfig "vogo/internal/service/system/config"
)

func TestGatewayCertificateRecordEncryptsPrivateKeyAndSupportsHotReload(t *testing.T) {
	files := writeTestCertificates(t)
	certificatePEM, err := os.ReadFile(files.serverCert)
	if err != nil {
		t.Fatal(err)
	}
	privateKeyPEM, err := os.ReadFile(files.serverKey)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	record, certificate, err := sealGatewayCertificateRecord(ctx, string(certificatePEM), string(privateKeyPEM), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(record)
	if bytes.Contains(raw, []byte("PRIVATE KEY")) || bytes.Contains(raw, privateKeyPEM) {
		t.Fatal("gateway TLS record leaked the private key")
	}
	if record.ChainCertificateCount < 2 || record.RootFingerprint == "" {
		t.Fatal("gateway TLS record did not retain verified fullchain metadata")
	}
	opened, err := openGatewayCertificateRecord(ctx, record)
	if err != nil || len(opened.Certificate) == 0 {
		t.Fatalf("encrypted gateway certificate record cannot be opened: %v", err)
	}

	service := New()
	service.installGatewayCertificate(certificate, "database")
	first, err := service.gatewayCertificateForHandshake(nil)
	if err != nil || first != certificate {
		t.Fatalf("initial gateway certificate was not installed: %v", err)
	}
	secondFiles := writeTestCertificates(t)
	secondCertificatePEM, _ := os.ReadFile(secondFiles.serverCert)
	secondPrivateKeyPEM, _ := os.ReadFile(secondFiles.serverKey)
	_, second, err := sealGatewayCertificateRecord(ctx, string(secondCertificatePEM), string(secondPrivateKeyPEM), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	service.installGatewayCertificate(second, "database")
	loaded, err := service.gatewayCertificateForHandshake(nil)
	if err != nil || loaded != second || loaded == first {
		t.Fatalf("new TLS handshakes did not observe the hot-reloaded certificate: %v", err)
	}
}

func TestGatewayCertificateRejectsIncompleteOrUnrelatedFullChain(t *testing.T) {
	files := writeTestCertificates(t)
	fullchain, err := os.ReadFile(files.serverCert)
	if err != nil {
		t.Fatal(err)
	}
	privateKey, err := os.ReadFile(files.serverKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := pem.Decode(fullchain)
	if leaf == nil {
		t.Fatal("test server leaf certificate is missing")
	}
	if _, _, err = parseGatewayCertificatePair(string(pem.EncodeToMemory(leaf)), string(privateKey)); err == nil {
		t.Fatal("gateway certificate without its issuer chain was accepted")
	}

	unrelatedFiles := writeTestCertificates(t)
	unrelatedRoot, err := os.ReadFile(unrelatedFiles.caCert)
	if err != nil {
		t.Fatal(err)
	}
	wrongChain := append(append([]byte(nil), pem.EncodeToMemory(leaf)...), unrelatedRoot...)
	if _, _, err = parseGatewayCertificatePair(string(wrongChain), string(privateKey)); err == nil {
		t.Fatal("gateway certificate with an unrelated root was accepted")
	}
}

func TestGatewayStartWaitsForCertificateAndIsConcurrentSafe(t *testing.T) {
	service := New()
	service.config = Config{Enabled: true, Address: "127.0.0.1:0", ReadTimeout: time.Minute, WriteTimeout: time.Second, PingInterval: time.Second, ShutdownPeriod: time.Second}
	service.gatewayEnabled = true
	service.gatewayInitialized = true
	service.gatewayContext = context.Background()
	listener := newBlockingListener()
	var listenCalls atomic.Int32
	service.gatewayListen = func(string, string) (net.Listener, error) {
		listenCalls.Add(1)
		return listener, nil
	}
	if err := service.startGateway(); !errors.Is(err, errGatewayCertificateMissing) {
		t.Fatalf("gateway without a certificate error=%v", err)
	}

	files := writeTestCertificates(t)
	certificatePEM, _ := os.ReadFile(files.serverCert)
	privateKeyPEM, _ := os.ReadFile(files.serverKey)
	certificate, _, err := parseGatewayCertificatePair(string(certificatePEM), string(privateKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	service.installGatewayCertificate(certificate, "database")

	var wait sync.WaitGroup
	errorsSeen := make(chan error, 8)
	for index := 0; index < 8; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			errorsSeen <- service.startGateway()
		}()
	}
	wait.Wait()
	close(errorsSeen)
	for startErr := range errorsSeen {
		if startErr != nil {
			t.Fatalf("concurrent gateway start failed: %v", startErr)
		}
	}
	if listenCalls.Load() != 1 {
		t.Fatalf("concurrent gateway starts opened %d listeners, want 1", listenCalls.Load())
	}
	if service.Address() == "" {
		t.Fatal("gateway did not start after a certificate became available")
	}
	if err = service.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayPortConflictKeepsManagementLifecycleAvailable(t *testing.T) {
	files := writeTestCertificates(t)
	certificatePEM, _ := os.ReadFile(files.serverCert)
	privateKeyPEM, _ := os.ReadFile(files.serverKey)
	certificate, _, err := parseGatewayCertificatePair(string(certificatePEM), string(privateKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	service := New()
	service.config = Config{Enabled: true, Address: "127.0.0.1:8443", ReadTimeout: time.Minute, WriteTimeout: time.Second, PingInterval: time.Second, ShutdownPeriod: time.Second}
	service.gatewayEnabled = true
	service.gatewayInitialized = true
	service.gatewayContext = context.Background()
	service.gatewayListen = func(string, string) (net.Listener, error) {
		return nil, fmt.Errorf("bind: address already in use")
	}
	service.installGatewayCertificate(certificate, "database")
	if err = service.startGateway(); err == nil {
		t.Fatal("gateway unexpectedly started on an occupied address")
	}
	state := service.gatewayRuntimeStatus()
	if state.Running || state.Reason != "gateway_start_failed" {
		t.Fatalf("gateway port conflict state=%+v", state)
	}
}

func TestAgentManagerStartKeepsManagementAvailableWhileCertificateIsMissing(t *testing.T) {
	t.Setenv("VOGO_AGENT_MANAGER_ENABLED", "true")
	t.Setenv("VOGO_AGENT_MANAGER_ADDRESS", "127.0.0.1:0")
	t.Setenv("VOGO_AGENT_MANAGER_CERT_FILE", "")
	t.Setenv("VOGO_AGENT_MANAGER_KEY_FILE", "")
	service := New()
	if err := service.RegisterProvider(fakeProvider{}); err != nil {
		t.Fatal(err)
	}
	service.gatewayTLSLoader = func(context.Context, Config) (*tls.Config, error) {
		return nil, errGatewayCertificateMissing
	}
	service.gatewayListen = func(string, string) (net.Listener, error) {
		t.Fatal("gateway listener must not open before a certificate exists")
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := service.Start(ctx); err != nil {
		t.Fatalf("missing gateway certificate stopped the management server startup: %v", err)
	}
	state := service.gatewayRuntimeStatus()
	if !state.Initialized || state.Running || state.Reason != "certificate_missing" {
		t.Fatalf("missing gateway certificate state=%+v", state)
	}
	if err := service.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// 没有配置加密主密钥时不能保存网关证书，原样返回「未配置主密钥」。
func TestGatewayCertificateSealRequiresMasterKey(t *testing.T) {
	files := writeTestCertificates(t)
	certificatePEM, _ := os.ReadFile(files.serverCert)
	privateKeyPEM, _ := os.ReadFile(files.serverKey)
	withoutMasterKey(t)
	if _, _, err := sealGatewayCertificateRecord(context.Background(), string(certificatePEM), string(privateKeyPEM), time.Now().UTC()); !errors.Is(err, envelope.ErrMasterKeyMissing) {
		t.Fatalf("sealing without a master key = %v, want ErrMasterKeyMissing", err)
	}
}

func TestGatewayCertificateRefreshInstallsHAUpdateAndRetainsLastGoodCertificate(t *testing.T) {
	record, expected := testGatewayCertificateRecord(t, time.Now().UTC().Add(time.Minute))
	service := New()
	service.config = Config{Enabled: true, Address: "127.0.0.1:0", ReadTimeout: time.Minute, WriteTimeout: time.Second, PingInterval: time.Second, ShutdownPeriod: time.Second}
	service.gatewayEnabled = true
	service.gatewayInitialized = true
	service.gatewayContext = context.Background()
	listener := newBlockingListener()
	service.gatewayListen = func(string, string) (net.Listener, error) { return listener, nil }
	current := record
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return current, true, nil
	}

	if err := service.refreshGatewayCertificateOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	loaded, err := service.gatewayCertificateForHandshake(nil)
	if err != nil || !bytes.Equal(loaded.Certificate[0], expected.Certificate[0]) {
		t.Fatalf("HA certificate refresh did not atomically install the database record: %v", err)
	}
	if state := service.gatewayRuntimeStatus(); !state.Running {
		t.Fatalf("HA certificate refresh did not start a waiting gateway: %+v", state)
	}
	lastGood := loaded
	lastVersion := service.gatewayCertificateRecordVersion
	current.UpdatedAt = time.Now().UTC().Add(2 * time.Minute).Format(time.RFC3339Nano)
	current.PrivateKeyEnvelope = "invalid"
	if err = service.refreshGatewayCertificateOnce(context.Background()); err == nil {
		t.Fatal("invalid HA certificate refresh was accepted")
	}
	loaded, err = service.gatewayCertificateForHandshake(nil)
	if err != nil || loaded != lastGood || service.gatewayCertificateRecordVersion != lastVersion {
		t.Fatal("failed HA certificate refresh replaced the last valid in-memory certificate")
	}
	if err = service.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayCertificateRefreshRetriesUnchangedDatabaseCertificate(t *testing.T) {
	record, certificate := testGatewayCertificateRecord(t, time.Now().UTC())
	service := New()
	service.config = Config{Enabled: true, Address: "127.0.0.1:0", ReadTimeout: time.Minute, WriteTimeout: time.Second, PingInterval: time.Second, ShutdownPeriod: time.Second}
	service.gatewayEnabled = true
	service.gatewayInitialized = true
	service.gatewayContext = context.Background()
	service.installGatewayCertificateRecord(certificate, record)
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return record, true, nil
	}
	listener := newBlockingListener()
	var listenCalls atomic.Int32
	service.gatewayListen = func(string, string) (net.Listener, error) {
		listenCalls.Add(1)
		return listener, nil
	}

	if err := service.refreshGatewayCertificateOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if state := service.gatewayRuntimeStatus(); !state.Running || listenCalls.Load() != 1 {
		t.Fatalf("unchanged database certificate did not restart the waiting Gateway: state=%+v calls=%d", state, listenCalls.Load())
	}
	if err := service.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayCertificateRefreshRetriesFileCertificateWithoutDatabaseRecord(t *testing.T) {
	files := writeTestCertificates(t)
	certificatePEM, _ := os.ReadFile(files.serverCert)
	privateKeyPEM, _ := os.ReadFile(files.serverKey)
	certificate, _, err := parseGatewayCertificatePair(string(certificatePEM), string(privateKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	service := New()
	service.config = Config{Enabled: true, Address: "127.0.0.1:0", ReadTimeout: time.Minute, WriteTimeout: time.Second, PingInterval: time.Second, ShutdownPeriod: time.Second}
	service.gatewayEnabled = true
	service.gatewayInitialized = true
	service.gatewayContext = context.Background()
	service.installGatewayCertificate(certificate, "file")
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return gatewayCertificateRecord{}, false, nil
	}
	listener := newBlockingListener()
	service.gatewayListen = func(string, string) (net.Listener, error) { return listener, nil }

	if err = service.refreshGatewayCertificateOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if state := service.gatewayRuntimeStatus(); !state.Running {
		t.Fatalf("file certificate did not restart the waiting Gateway: %+v", state)
	}
	if err = service.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayCertificateRefreshRetriesFileCertificateWhenDatabaseReadFails(t *testing.T) {
	files := writeTestCertificates(t)
	certificatePEM, _ := os.ReadFile(files.serverCert)
	privateKeyPEM, _ := os.ReadFile(files.serverKey)
	certificate, _, err := parseGatewayCertificatePair(string(certificatePEM), string(privateKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	service := New()
	service.config = Config{Enabled: true, Address: "127.0.0.1:0", ReadTimeout: time.Minute, WriteTimeout: time.Second, PingInterval: time.Second, ShutdownPeriod: time.Second}
	service.gatewayEnabled = true
	service.gatewayInitialized = true
	service.gatewayContext = context.Background()
	service.installGatewayCertificate(certificate, "file")
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return gatewayCertificateRecord{}, false, fmt.Errorf("database read failed")
	}
	listener := newBlockingListener()
	service.gatewayListen = func(string, string) (net.Listener, error) { return listener, nil }

	if err = service.refreshGatewayCertificateOnce(context.Background()); err == nil {
		t.Fatal("database refresh error was hidden")
	}
	if state := service.gatewayRuntimeStatus(); !state.Running {
		t.Fatalf("file certificate did not restart the Gateway while the database was unavailable: %+v", state)
	}
	if err = service.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestGatewayCertificateRefreshLoopStopsWithLifecycleContext(t *testing.T) {
	service := New()
	called := make(chan struct{}, 1)
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		select {
		case called <- struct{}{}:
		default:
		}
		return gatewayCertificateRecord{}, false, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		service.gatewayCertificateRefreshLoop(ctx, time.Millisecond)
		close(done)
	}()
	select {
	case <-called:
		cancel()
	case <-time.After(time.Second):
		t.Fatal("gateway certificate refresh loop did not poll")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("gateway certificate refresh loop did not stop with its context")
	}
}

func TestGatewayCertificateRefreshRollsBackWhenWaitingGatewayCannotStart(t *testing.T) {
	oldRecord, oldCertificate := testGatewayCertificateRecord(t, time.Now().UTC())
	newRecord, _ := testGatewayCertificateRecord(t, time.Now().UTC().Add(time.Minute))
	service := New()
	service.config = Config{Enabled: true, Address: "127.0.0.1:8443", ReadTimeout: time.Minute, WriteTimeout: time.Second, PingInterval: time.Second, ShutdownPeriod: time.Second}
	service.gatewayEnabled = true
	service.gatewayInitialized = true
	service.gatewayContext = context.Background()
	service.installGatewayCertificateRecord(oldCertificate, oldRecord)
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return newRecord, true, nil
	}
	service.gatewayListen = func(string, string) (net.Listener, error) {
		return nil, fmt.Errorf("bind: address already in use")
	}
	if err := service.refreshGatewayCertificateOnce(context.Background()); err == nil {
		t.Fatal("certificate refresh ignored a gateway restart failure")
	}
	loaded, err := service.gatewayCertificateForHandshake(nil)
	if err != nil || loaded != oldCertificate || service.gatewayCertificateRecordVersion != gatewayCertificateRecordVersion(oldRecord) {
		t.Fatal("gateway refresh start failure did not retain the previous valid certificate")
	}
}

func TestGatewayCertificateFileFallbackDoesNotRequireMasterKey(t *testing.T) {
	files := writeTestCertificates(t)
	withoutMasterKey(t)
	service := New()
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return gatewayCertificateRecord{}, false, fmt.Errorf("database unavailable")
	}
	config := Config{CertFile: files.serverCert, KeyFile: files.serverKey}
	if _, err := service.loadManagedMutualTLSConfig(context.Background(), config); err != nil {
		t.Fatalf("file certificate fallback unexpectedly required the master key: %v", err)
	}
	if service.gatewayCertificateSource != "file" {
		t.Fatalf("gateway certificate source = %q, want file", service.gatewayCertificateSource)
	}
}

func TestGatewayCertificateUsesAnInternalSystemConfigKey(t *testing.T) {
	if _, defined := systemconfig.DefinitionFor(gatewayCertificateConfigKey); defined {
		t.Fatalf("gateway certificate key %q must not be a system config definition", gatewayCertificateConfigKey)
	}
}

// withoutMasterKey 让本测试里的加密配置没有主密钥，测试结束后恢复测试用的本地主密钥。
func withoutMasterKey(t *testing.T) {
	t.Helper()
	envelope.SetLoader(func(context.Context) (envelope.Settings, error) { return envelope.DefaultSettings(), nil })
	t.Cleanup(func() { envelope.SetLoader(nil) })
}

func testGatewayCertificateRecord(t *testing.T, updatedAt time.Time) (gatewayCertificateRecord, *tls.Certificate) {
	t.Helper()
	files := writeTestCertificates(t)
	certificatePEM, err := os.ReadFile(files.serverCert)
	if err != nil {
		t.Fatal(err)
	}
	privateKeyPEM, err := os.ReadFile(files.serverKey)
	if err != nil {
		t.Fatal(err)
	}
	record, certificate, err := sealGatewayCertificateRecord(context.Background(), string(certificatePEM), string(privateKeyPEM), updatedAt)
	if err != nil {
		t.Fatal(err)
	}
	return record, certificate
}

type blockingListener struct {
	closed chan struct{}
	once   sync.Once
}

func newBlockingListener() *blockingListener {
	return &blockingListener{closed: make(chan struct{})}
}

func (l *blockingListener) Accept() (net.Conn, error) {
	<-l.closed
	return nil, net.ErrClosed
}

func (l *blockingListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *blockingListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 18443}
}
