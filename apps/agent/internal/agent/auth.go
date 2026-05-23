package agent

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	agentHeaderId                     = "X-Agent-Id"
	agentHeaderTimestamp              = "X-Agent-Timestamp"
	agentHeaderNonce                  = "X-Agent-Nonce"
	agentHeaderSignature              = "X-Agent-Signature"
	agentHeaderCertificateFingerprint = "X-Agent-Certificate-Fingerprint"
)

type Credential struct {
	Certificate    *x509.Certificate
	CertificatePEM []byte
	PrivateKey     *rsa.PrivateKey
	PrivateKeyPEM  []byte
	CACertPEM      []byte
	Fingerprint    string
}

func BuildAuthHeaders(config Config, credential *Credential, now time.Time, nonce string) (http.Header, error) {
	if strings.TrimSpace(config.AgentId) == "" {
		return nil, fmt.Errorf("agent.id 不能为空")
	}
	if credential == nil || credential.PrivateKey == nil || credential.Certificate == nil {
		return nil, fmt.Errorf("agent credential 不能为空")
	}
	if strings.TrimSpace(nonce) == "" {
		return nil, fmt.Errorf("agent nonce 不能为空")
	}
	path, err := agentSignPath(config.ServerURL)
	if err != nil {
		return nil, err
	}
	timestamp := strconv.FormatInt(now.Unix(), 10)
	signature, err := signAgentCertificateRequest(credential.PrivateKey, config.AgentId, timestamp, nonce, path)
	if err != nil {
		return nil, err
	}
	headers := http.Header{}
	headers.Set(agentHeaderId, config.AgentId)
	headers.Set(agentHeaderTimestamp, timestamp)
	headers.Set(agentHeaderNonce, nonce)
	headers.Set(agentHeaderCertificateFingerprint, credential.Fingerprint)
	headers.Set(agentHeaderSignature, signature)
	return headers, nil
}

func newAgentNonce() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成 agent nonce 失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func signAgentCertificateRequest(privateKey *rsa.PrivateKey, agentId, timestamp, nonce, path string) (string, error) {
	digest := agentCanonicalDigest(agentId, timestamp, nonce, path)
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("生成 agent 签名失败: %w", err)
	}
	return "rsa-sha256=" + base64.StdEncoding.EncodeToString(signature), nil
}

func agentCanonicalDigest(agentId, timestamp, nonce, path string) [sha256.Size]byte {
	canonical := strings.Join([]string{agentId, timestamp, nonce, path}, "\n")
	return sha256.Sum256([]byte(canonical))
}

func certificateFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func pemEncodeCertificate(raw []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
}

func agentSignPath(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("解析 agent serverUrl 失败: %w", err)
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	return path, nil
}
