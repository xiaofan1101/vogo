package client

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	agentlogging "vogo-agent-client/logging"
	"vogo-task-agent/internal/config"
	"vogo-task-agent/internal/protocol"
)

const (
	enrollmentPath             = "/api/v1/agent/enroll"
	enrollmentPendingSuffix    = ".enrollment-pending"
	maxEnrollmentResponseBytes = 256 * 1024
	enrollmentRequestTimeout   = 30 * time.Second
	minimumEnrollmentRetry     = time.Second
	minimumEnrollmentRetryMax  = 5 * time.Second
)

type enrollmentRequest struct {
	Name   string `json:"name"`
	CSRPEM string `json:"csrPem"`
}

type enrollmentResult struct {
	BearerToken         string `json:"bearerToken"`
	CertificatePEM      string `json:"certificatePem"`
	CertificateNotAfter string `json:"certificateNotAfter"`
}

type enrollmentResponse struct {
	Code    int               `json:"code"`
	Message string            `json:"message"`
	Data    *enrollmentResult `json:"data"`
}

// EnsureCredentials enrolls a new Agent only when its durable node credential
// or mTLS certificate is missing or approaching expiry. The private key is
// generated and retained locally; only its signed CSR is sent to Server.
func EnsureCredentials(ctx context.Context, cfg config.ServerConfig, tenantID, environment, machineID, agentID string) error {
	ready, err := credentialsReady(cfg, tenantID, environment, machineID, agentID)
	if err != nil {
		return err
	}
	if ready {
		return nil
	}
	if !cfg.AutomaticEnrollmentConfigured() {
		return errors.New("Agent credentials are missing or expire soon and automatic enrollment is not configured")
	}
	if err = ValidateEnrollmentConfiguration(cfg, tenantID, machineID, agentID); err != nil {
		return err
	}
	privateKey, keyPEM, err := loadOrCreateEnrollmentKey(cfg.TLS.KeyFile)
	if err != nil {
		return err
	}
	// Persist the Agent-owned key before contacting Server. If Server commits
	// the enrollment but the process exits before all returned credentials are
	// stored, the pending marker makes the next start retry with the same key.
	if err = writeCredentialFile(cfg.TLS.KeyFile, keyPEM, 0o600); err != nil {
		return fmt.Errorf("persist Agent private key before enrollment: %w", err)
	}
	pendingPath := cfg.TLS.CertFile + enrollmentPendingSuffix
	if err = writeCredentialFile(pendingPath, []byte("pending\n"), 0o600); err != nil {
		return fmt.Errorf("persist Agent enrollment marker: %w", err)
	}
	csrPEM, err := createCSR(privateKey, agentID)
	if err != nil {
		return err
	}
	result, err := requestEnrollment(ctx, cfg, tenantID, environment, machineID, agentID, string(csrPEM))
	if err != nil {
		return err
	}
	if err = validateIssuedIdentity(result.CertificatePEM, privateKey, tenantID, environment, machineID, agentID); err != nil {
		return fmt.Errorf("validate enrolled Agent certificate: %w", err)
	}
	if strings.TrimSpace(result.BearerToken) == "" {
		return errors.New("enrollment response contains an empty bearer token")
	}
	if err = writeCredentialFile(cfg.TLS.CertFile, []byte(result.CertificatePEM), 0o600); err != nil {
		return fmt.Errorf("persist Agent certificate: %w", err)
	}
	if err = writeCredentialFile(cfg.BearerTokenFile, []byte(result.BearerToken+"\n"), 0o600); err != nil {
		return fmt.Errorf("persist Agent bearer token: %w", err)
	}
	if err = os.Remove(pendingPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear Agent enrollment marker: %w", err)
	}
	return nil
}

// WaitForCredentials keeps the Agent alive while its first enrollment is not
// ready yet. EnsureCredentials remains a single attempt so certificate renewal
// can keep its existing bounded retry loop.
func WaitForCredentials(
	ctx context.Context,
	cfg config.ServerConfig,
	tenantID, environment, machineID, agentID string,
	logger agentlogging.Logger,
) error {
	if logger == nil {
		logger = agentlogging.Default()
	}
	minimum, maximum := credentialEnrollmentRetryBounds(cfg)
	return waitForCredentials(ctx, minimum, maximum, logger, func(attemptCtx context.Context) error {
		return EnsureCredentials(attemptCtx, cfg, tenantID, environment, machineID, agentID)
	})
}

func waitForCredentials(
	ctx context.Context,
	minimum, maximum time.Duration,
	logger agentlogging.Logger,
	ensure func(context.Context) error,
) error {
	retryAfter := minimum
	for {
		err := ensure(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		logger.Warn("Agent credentials are not ready; retrying", "error", err, "retryAfter", retryAfter.String())
		if !waitContext(ctx, retryAfter) {
			return ctx.Err()
		}
		retryAfter = nextCredentialEnrollmentRetry(retryAfter, maximum)
	}
}

func credentialEnrollmentRetryBounds(cfg config.ServerConfig) (time.Duration, time.Duration) {
	minimum := cfg.ReconnectMin
	if minimum < minimumEnrollmentRetry {
		minimum = minimumEnrollmentRetry
	}
	maximum := cfg.ReconnectMax
	if maximum < minimumEnrollmentRetryMax {
		maximum = minimumEnrollmentRetryMax
	}
	if maximum < minimum {
		maximum = minimum
	}
	return minimum, maximum
}

func nextCredentialEnrollmentRetry(current, maximum time.Duration) time.Duration {
	if current >= maximum || current > maximum/2 {
		return maximum
	}
	return current * 2
}

func ValidateEnrollmentConfiguration(cfg config.ServerConfig, tenantID, machineID, agentID string) error {
	if !cfg.AutomaticEnrollmentConfigured() {
		return errors.New("server bearerTokenFile and TLS credential paths are required for automatic enrollment")
	}
	if strings.TrimSpace(cfg.BearerTokenFile) == "" || len(cfg.TLS.CAPEM) == 0 ||
		strings.TrimSpace(cfg.TLS.CertFile) == "" || strings.TrimSpace(cfg.TLS.KeyFile) == "" {
		return errors.New("automatic enrollment requires an embedded Server CA and writable bearerTokenFile, certFile and keyFile paths")
	}
	if err := protocol.ValidateAgentID(agentID); err != nil {
		return err
	}
	if err := protocol.ValidateAgentID(machineID); err != nil {
		return err
	}
	if strings.TrimSpace(tenantID) == "" {
		return errors.New("agent tenant ID is required for automatic enrollment")
	}
	if _, err := buildServerTLSConfig(cfg.TLS); err != nil {
		return err
	}
	for _, path := range []string{cfg.BearerTokenFile, cfg.TLS.CertFile, cfg.TLS.KeyFile} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("create Agent credential directory: %w", err)
		}
	}
	return nil
}

func credentialsReady(cfg config.ServerConfig, tenantID, environment, machineID, agentID string) (bool, error) {
	if info, err := os.Stat(cfg.TLS.CertFile + enrollmentPendingSuffix); err == nil {
		if !info.Mode().IsRegular() {
			return false, errors.New("Agent enrollment marker must be a regular file")
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("inspect Agent enrollment marker: %w", err)
	}
	if _, err := serverTokenProvider(cfg)(); err != nil {
		if errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "empty") {
			return false, nil
		}
		return false, err
	}
	pair, err := tls.LoadX509KeyPair(cfg.TLS.CertFile, cfg.TLS.KeyFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("load Agent mTLS identity: %w", err)
	}
	if len(pair.Certificate) == 0 {
		return false, errors.New("Agent mTLS certificate chain is empty")
	}
	certificate, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return false, fmt.Errorf("parse Agent mTLS certificate: %w", err)
	}
	if err = validateCertificateIdentity(certificate, tenantID, environment, machineID, agentID); err != nil {
		return false, err
	}
	renewBefore := certificateRenewBefore(certificate)
	return time.Now().UTC().Add(renewBefore).Before(certificate.NotAfter), nil
}

func nextCredentialRenewalDelay(cfg config.TLSConfig, now time.Time) (time.Duration, error) {
	pair, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return 0, fmt.Errorf("load Agent mTLS identity for renewal: %w", err)
	}
	if len(pair.Certificate) == 0 {
		return 0, errors.New("Agent mTLS certificate chain is empty")
	}
	certificate, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return 0, fmt.Errorf("parse Agent mTLS certificate for renewal: %w", err)
	}
	delay := certificate.NotAfter.Add(-certificateRenewBefore(certificate)).Sub(now.UTC())
	if delay < 0 {
		return 0, nil
	}
	return delay, nil
}

func certificateRenewBefore(certificate *x509.Certificate) time.Duration {
	if certificate == nil {
		return time.Minute
	}
	lifetime := certificate.NotAfter.Sub(certificate.NotBefore)
	renewBefore := lifetime / 10
	if renewBefore > 24*time.Hour {
		renewBefore = 24 * time.Hour
	}
	if renewBefore < time.Minute {
		renewBefore = time.Minute
	}
	return renewBefore
}

func requestEnrollment(ctx context.Context, cfg config.ServerConfig, tenantID, environment, machineID, agentID, csrPEM string) (*enrollmentResult, error) {
	token, ticketUsed, err := enrollmentAuthorization(cfg)
	if err != nil {
		return nil, err
	}
	result, err := requestEnrollmentOnce(ctx, cfg, token, tenantID, environment, machineID, agentID, csrPEM)
	var requestErr *enrollmentRequestError
	if err != nil && strings.TrimSpace(token) != "" && errors.As(err, &requestErr) && requestErr.Status == http.StatusUnauthorized {
		// The Server may have committed a credential rotation before its response
		// was lost. Retry without the now-stale bearer; the enrollment endpoint
		// still requires proof of the existing Agent-owned private key and keeps a
		// new identity pending unless a valid one-time ticket was accepted.
		result, err = requestEnrollmentOnce(ctx, cfg, "", tenantID, environment, machineID, agentID, csrPEM)
	}
	_ = ticketUsed // Server consumes a footer ticket atomically; the executable stays immutable.
	return result, err
}

type enrollmentRequestError struct {
	Status  int
	Code    int
	Message string
}

func (e *enrollmentRequestError) Error() string {
	return fmt.Sprintf("Agent enrollment rejected (code %d): %s", e.Code, e.Message)
}

func requestEnrollmentOnce(ctx context.Context, cfg config.ServerConfig, token, tenantID, environment, machineID, agentID, csrPEM string) (*enrollmentResult, error) {
	endpoint, err := enrollmentURL(cfg.URL)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(enrollmentRequest{Name: agentID, CSRPEM: csrPEM})
	if err != nil {
		return nil, fmt.Errorf("encode Agent enrollment request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create Agent enrollment request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(token) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	request.Header.Set("X-Agent-Tenant-ID", tenantID)
	request.Header.Set("X-Agent-ID", agentID)
	request.Header.Set("X-Agent-Machine-ID", machineID)
	request.Header.Set("X-Agent-Type", "task")
	request.Header.Set("X-Agent-Environment", environment)
	request.Header.Set("X-Agent-Protocol-Version", protocol.Version)
	tlsConfig, err := buildServerTLSConfig(cfg.TLS)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout:   enrollmentRequestTimeout,
		Transport: &http.Transport{TLSClientConfig: tlsConfig},
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request Agent enrollment: %w", err)
	}
	defer response.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxEnrollmentResponseBytes))
	decoder.DisallowUnknownFields()
	var envelope enrollmentResponse
	if err = decoder.Decode(&envelope); err != nil {
		return nil, fmt.Errorf("decode Agent enrollment response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 || envelope.Code != 0 || envelope.Data == nil {
		message := strings.TrimSpace(envelope.Message)
		if message == "" {
			message = http.StatusText(response.StatusCode)
		}
		return nil, &enrollmentRequestError{Status: response.StatusCode, Code: envelope.Code, Message: message}
	}
	return envelope.Data, nil
}

func enrollmentAuthorization(cfg config.ServerConfig) (string, bool, error) {
	if token, err := serverTokenProvider(cfg)(); err == nil {
		return token, false, nil
	} else if strings.TrimSpace(cfg.BearerToken) != "" || (strings.TrimSpace(cfg.BearerTokenFile) != "" && !errors.Is(err, os.ErrNotExist) && !strings.Contains(err.Error(), "no such file") && !strings.Contains(err.Error(), "empty")) {
		return "", false, err
	}
	if strings.TrimSpace(cfg.EnrollmentToken) == "" {
		return "", false, nil
	}
	return strings.TrimSpace(cfg.EnrollmentToken), true, nil
}

func enrollmentURL(value string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "wss" || parsed.Host == "" {
		return "", errors.New("server.url must be an absolute WSS URL")
	}
	parsed.Scheme = "https"
	parsed.Path = enrollmentPath
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

func buildServerTLSConfig(cfg config.TLSConfig) (*tls.Config, error) {
	rootCAs := x509.NewCertPool()
	if !rootCAs.AppendCertsFromPEM(cfg.CAPEM) {
		return nil, errors.New("embedded Server CA contains no certificates")
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		ServerName: strings.TrimSpace(cfg.ServerName),
		RootCAs:    rootCAs,
	}, nil
}

func loadOrCreateEnrollmentKey(path string) (*ecdsa.PrivateKey, []byte, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		key, parseErr := parseEnrollmentPrivateKey(raw)
		return key, raw, parseErr
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("read Agent private key: %w", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate Agent private key: %w", err)
	}
	raw, err = x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("encode Agent private key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})
	return key, keyPEM, nil
}

func createEnrollmentMaterial(agentID string) ([]byte, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	csr, err := createCSR(key, agentID)
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), csr, err
}

func createCSR(key *ecdsa.PrivateKey, agentID string) ([]byte, error) {
	if key == nil || key.Curve != elliptic.P256() {
		return nil, errors.New("Agent enrollment key must use ECDSA P-256")
	}
	raw, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: agentID},
	}, key)
	if err != nil {
		return nil, fmt.Errorf("create Agent CSR: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: raw}), nil
}

func validateEnrollmentMaterial(keyPEM, csrPEM []byte, agentID string) error {
	key, err := parseEnrollmentPrivateKey(keyPEM)
	if err != nil {
		return err
	}
	block, rest := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("invalid Agent enrollment CSR PEM")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil || csr.Subject.CommonName != agentID {
		return errors.New("invalid Agent enrollment CSR")
	}
	if !publicKeysEqual(csr.PublicKey, &key.PublicKey) {
		return errors.New("Agent enrollment CSR and private key do not match")
	}
	return nil
}

func parseEnrollmentPrivateKey(raw []byte) (*ecdsa.PrivateKey, error) {
	block, rest := pem.Decode(raw)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("Agent private key must be one PEM key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse Agent private key: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("Agent private key must use ECDSA P-256")
	}
	return key, nil
}

func validateIssuedIdentity(certificatePEM string, key *ecdsa.PrivateKey, tenantID, environment, machineID, agentID string) error {
	block, rest := pem.Decode([]byte(strings.TrimSpace(certificatePEM)))
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("enrollment response contains invalid certificate PEM")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return err
	}
	if !publicKeysEqual(certificate.PublicKey, &key.PublicKey) {
		return errors.New("enrolled certificate does not match the local private key")
	}
	if err = validateCertificateIdentity(certificate, tenantID, environment, machineID, agentID); err != nil {
		return err
	}
	if !certificate.NotAfter.After(time.Now().UTC()) {
		return errors.New("enrolled certificate is already expired")
	}
	return nil
}

func validateCertificateIdentity(certificate *x509.Certificate, tenantID, environment, machineID, agentID string) error {
	wantPath := "/tenant/" + tenantID + "/environment/" + environment + "/machine/" + machineID + "/agent/task/" + agentID
	for _, identity := range certificate.URIs {
		if identity.Scheme == "spiffe" && identity.Host == "vogo" && identity.Path == wantPath {
			return nil
		}
	}
	return errors.New("Agent certificate identity does not match tenant, environment, machine, type and Agent ID")
}

func publicKeysEqual(left, right any) bool {
	leftDER, leftErr := x509.MarshalPKIXPublicKey(left)
	rightDER, rightErr := x509.MarshalPKIXPublicKey(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftDER, rightDER)
}

func writeCredentialFile(path string, raw []byte, permission os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".credential-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err = temporary.Chmod(permission); err == nil {
		_, err = temporary.Write(raw)
	}
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}
