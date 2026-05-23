package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	clientCertFile = "client.crt"
	clientKeyFile  = "client.key"
	caCertFile     = "ca.crt"
)

type EnrollRequest struct {
	AgentId      string   `json:"agentId"`
	Hostname     string   `json:"hostname"`
	Capabilities []string `json:"capabilities"`
	EnrollToken  string   `json:"enrollToken"`
	CsrPem       string   `json:"csrPem"`
}

type EnrollResponse struct {
	AgentId          string `json:"agentId"`
	CertificatePem   string `json:"certificatePem"`
	CaCertificatePem string `json:"caCertificatePem"`
	Fingerprint      string `json:"fingerprint"`
	DispatchAllowed  bool   `json:"dispatchAllowed"`
}

type CredentialManager struct {
	config Config
	client *http.Client
}

func NewCredentialManager(config Config, client *http.Client) *CredentialManager {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &CredentialManager{config: config, client: client}
}

func (m *CredentialManager) LoadOrEnroll(ctx context.Context) (*Credential, error) {
	if credential, err := LoadCredentialFromDir(m.config.CredentialDir); err == nil && credential.Certificate.NotAfter.After(time.Now().Add(10*time.Minute)) {
		return credential, nil
	}
	return m.enroll(ctx)
}

func LoadCredentialFromDir(dir string) (*Credential, error) {
	certPEM, err := os.ReadFile(filepath.Join(dir, clientCertFile))
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(filepath.Join(dir, clientKeyFile))
	if err != nil {
		return nil, err
	}
	caPEM, err := os.ReadFile(filepath.Join(dir, caCertFile))
	if err != nil {
		return nil, err
	}
	cert, err := parseCertificatePEM(certPEM)
	if err != nil {
		return nil, err
	}
	key, err := parseRSAPrivateKeyPEM(keyPEM)
	if err != nil {
		return nil, err
	}
	return &Credential{
		Certificate:    cert,
		CertificatePEM: certPEM,
		PrivateKey:     key,
		PrivateKeyPEM:  keyPEM,
		CACertPEM:      caPEM,
		Fingerprint:    certificateFingerprint(cert),
	}, nil
}

func (m *CredentialManager) enroll(ctx context.Context) (*Credential, error) {
	if m.config.EnrollToken == "" {
		return nil, fmt.Errorf("agent.enrollToken 不能为空")
	}
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("生成 agent 私钥失败: %w", err)
	}
	keyPEM := pemEncodeRSAPrivateKey(privateKey)
	csrPEM, err := createAgentCSR(m.config.AgentId, privateKey)
	if err != nil {
		return nil, err
	}
	payload := EnrollRequest{
		AgentId:      m.config.AgentId,
		Hostname:     m.config.Hostname,
		Capabilities: m.config.Capabilities,
		EnrollToken:  m.config.EnrollToken,
		CsrPem:       string(csrPEM),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.config.EnrollURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("agent 注册失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		content, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("agent 注册失败: %s %s", resp.Status, string(content))
	}
	var response EnrollResponse
	if err := decodeEnrollResponse(resp.Body, &response); err != nil {
		return nil, err
	}
	certPEM := []byte(response.CertificatePem)
	caPEM := []byte(response.CaCertificatePem)
	cert, err := parseCertificatePEM(certPEM)
	if err != nil {
		return nil, err
	}
	credential := &Credential{
		Certificate:    cert,
		CertificatePEM: certPEM,
		PrivateKey:     privateKey,
		PrivateKeyPEM:  keyPEM,
		CACertPEM:      caPEM,
		Fingerprint:    response.Fingerprint,
	}
	if credential.Fingerprint == "" {
		credential.Fingerprint = certificateFingerprint(cert)
	}
	if err := saveCredentialToDir(m.config.CredentialDir, credential); err != nil {
		return nil, err
	}
	return credential, nil
}

func decodeEnrollResponse(reader io.Reader, target *EnrollResponse) error {
	var raw struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	content, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(content, &raw); err == nil && len(raw.Data) > 0 {
		return json.Unmarshal(raw.Data, target)
	}
	return json.Unmarshal(content, target)
}

func saveCredentialToDir(dir string, credential *Credential) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, clientCertFile), credential.CertificatePEM, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, caCertFile), credential.CACertPEM, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, clientKeyFile), credential.PrivateKeyPEM, 0o600)
}

func createAgentCSR(agentId string, privateKey *rsa.PrivateKey) ([]byte, error) {
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: agentId},
	}, privateKey)
	if err != nil {
		return nil, fmt.Errorf("生成 agent CSR 失败: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}), nil
}

func parseCertificatePEM(content []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(content)
	if block == nil {
		return nil, fmt.Errorf("证书 PEM 无效")
	}
	return x509.ParseCertificate(block.Bytes)
}

func parseRSAPrivateKeyPEM(content []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(content)
	if block == nil {
		return nil, fmt.Errorf("私钥 PEM 无效")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("私钥不是 RSA 格式")
	}
	return key, nil
}

func pemEncodeRSAPrivateKey(key *rsa.PrivateKey) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
}

func generateSelfSignedTestCredential() (*rsa.PrivateKey, *x509.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber:          newSerialNumber(),
		Subject:               pkix.Name{CommonName: "agent-a"},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(raw)
	return key, cert, err
}

func newSerialNumber() *big.Int {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return serial
}
