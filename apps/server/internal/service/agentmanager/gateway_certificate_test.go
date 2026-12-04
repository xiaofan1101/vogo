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

	"vogo/internal/security/agentsecret"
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
	keyring := agentsecret.Keyring{PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{}}
	record, certificate, err := sealGatewayCertificateRecord(keyring, string(certificatePEM), string(privateKeyPEM), time.Now().UTC())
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
	opened, _, err := openGatewayCertificateRecord(keyring, record)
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
	_, second, err := sealGatewayCertificateRecord(keyring, string(secondCertificatePEM), string(secondPrivateKeyPEM), time.Now().UTC())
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
	service.encryptionMigrator = func(context.Context, agentsecret.Keyring) error { return nil }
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

func TestDisabledAgentManagerDoesNotRequireEncryptionKey(t *testing.T) {
	t.Setenv("VOGO_AGENT_MANAGER_ENABLED", "false")
	t.Setenv("VOGO_AGENT_MANAGER_AES_KEY", "invalid")
	t.Setenv("VOGO_AGENT_MANAGER_AES_KEY_ID", "v1")
	t.Setenv("VOGO_AGENT_MANAGER_AES_PREVIOUS_KEYS", "{}")
	service := New()
	if err := service.Start(context.Background()); err != nil {
		t.Fatalf("disabled Agent Manager unexpectedly required an encryption key: %v", err)
	}
}

func TestGatewayCertificateRefreshInstallsHAUpdateAndRetainsLastGoodCertificate(t *testing.T) {
	keyring := agentsecret.Keyring{PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{}}
	record, expected := testGatewayCertificateRecord(t, keyring, time.Now().UTC().Add(time.Minute))
	service := New()
	service.secretKeys = cloneAgentSecretKeyring(keyring)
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
	current.PrivateKeyEnvelope.Ciphertext = "invalid"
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
	keyring := agentsecret.Keyring{PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{}}
	record, certificate := testGatewayCertificateRecord(t, keyring, time.Now().UTC())
	service := New()
	service.secretKeys = cloneAgentSecretKeyring(keyring)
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
	keyring := agentsecret.Keyring{PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{}}
	oldRecord, oldCertificate := testGatewayCertificateRecord(t, keyring, time.Now().UTC())
	newRecord, _ := testGatewayCertificateRecord(t, keyring, time.Now().UTC().Add(time.Minute))
	service := New()
	service.secretKeys = cloneAgentSecretKeyring(keyring)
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

func TestGatewayCertificateRefreshLazilyRotatesPreviousKeyWithoutVersionLoop(t *testing.T) {
	oldKeyring := agentsecret.Keyring{
		PrimaryID: "v1", Primary: []byte("12345678901234567890123456789012"), Previous: map[string][]byte{},
	}
	newKeyring := agentsecret.Keyring{
		PrimaryID: "v2", Primary: []byte("abcdefghijklmnopqrstuvwxyz123456"),
		Previous: map[string][]byte{"v1": oldKeyring.Primary},
	}
	record, certificate := testGatewayCertificateRecord(t, oldKeyring, time.Now().UTC())
	originalVersion := gatewayCertificateRecordVersion(record)
	current := record
	service := New()
	service.secretKeys = cloneAgentSecretKeyring(newKeyring)
	service.installGatewayCertificateRecord(certificate, record)
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return current, true, nil
	}
	rotationCalls := 0
	service.gatewayRecordRotator = func(_ context.Context, expected, rotated gatewayCertificateRecord) (bool, error) {
		rotationCalls++
		if expected != current {
			return false, fmt.Errorf("rotation did not compare the persisted record")
		}
		current = rotated
		return true, nil
	}

	if err := service.refreshGatewayCertificateOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rotationCalls != 1 || current.PrivateKeyEnvelope.KeyID != "v2" {
		t.Fatalf("gateway envelope was not rotated once: calls=%d keyId=%q", rotationCalls, current.PrivateKeyEnvelope.KeyID)
	}
	if gatewayCertificateRecordVersion(current) != originalVersion {
		t.Fatal("envelope-only rotation changed the logical certificate version and can cause an HA refresh loop")
	}
	withoutPrevious := newKeyring
	withoutPrevious.Previous = map[string][]byte{}
	if _, needsRotation, err := openGatewayCertificateRecord(withoutPrevious, current); err != nil || needsRotation {
		t.Fatalf("rotated gateway record still depends on the previous key: rotate=%v err=%v", needsRotation, err)
	}
	raw, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("PRIVATE KEY")) {
		t.Fatal("gateway lazy rotation persisted plaintext private key material")
	}
	if err = service.refreshGatewayCertificateOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rotationCalls != 1 {
		t.Fatalf("current envelope was rotated repeatedly: calls=%d", rotationCalls)
	}
}

func TestGatewayCertificateFileFallbackDoesNotRequireDatabaseEncryptionKey(t *testing.T) {
	files := writeTestCertificates(t)
	t.Setenv("VOGO_AGENT_MANAGER_AES_KEY", "invalid")
	t.Setenv("VOGO_AGENT_MANAGER_AES_KEY_ID", "v1")
	service := New()
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return gatewayCertificateRecord{}, false, fmt.Errorf("database unavailable")
	}
	config := Config{CertFile: files.serverCert, KeyFile: files.serverKey}
	if _, err := service.loadManagedMutualTLSConfig(context.Background(), config); err != nil {
		t.Fatalf("file certificate fallback unexpectedly required the database encryption key: %v", err)
	}
	if service.gatewayCertificateSource != "file" {
		t.Fatalf("gateway certificate source = %q, want file", service.gatewayCertificateSource)
	}
}

func TestEncryptionMigrationSkipsUnreadableGatewayRecordOnlyAfterFileFallback(t *testing.T) {
	files := writeTestCertificates(t)
	certificatePEM, _ := os.ReadFile(files.serverCert)
	privateKeyPEM, _ := os.ReadFile(files.serverKey)
	certificate, _, err := parseGatewayCertificatePair(string(certificatePEM), string(privateKeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	service := New()
	service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
		return gatewayCertificateRecord{}, false, fmt.Errorf("invalid database record")
	}
	service.installGatewayCertificate(certificate, "file")
	if _, exists, loadErr := service.gatewayRecordForEncryptionMigration(context.Background()); loadErr != nil || exists {
		t.Fatalf("file fallback did not isolate an unreadable Gateway database record: exists=%v err=%v", exists, loadErr)
	}

	service.installGatewayCertificate(certificate, "database")
	if _, _, loadErr := service.gatewayRecordForEncryptionMigration(context.Background()); loadErr == nil {
		t.Fatal("database certificate source hid an unreadable Gateway record from startup migration")
	}
}

// 网关证书存在平台租户的系统配置里，用的是配置定义之外的内部键：系统配置页不显示，通用保存也改不了它。
func TestGatewayCertificateUsesAnInternalSystemConfigKey(t *testing.T) {
	if _, defined := systemconfig.DefinitionFor(gatewayCertificateConfigKey); defined {
		t.Fatalf("gateway certificate key %q must not be a system config definition", gatewayCertificateConfigKey)
	}
}

func testGatewayCertificateRecord(t *testing.T, keyring agentsecret.Keyring, updatedAt time.Time) (gatewayCertificateRecord, *tls.Certificate) {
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
	record, certificate, err := sealGatewayCertificateRecord(keyring, string(certificatePEM), string(privateKeyPEM), updatedAt)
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
