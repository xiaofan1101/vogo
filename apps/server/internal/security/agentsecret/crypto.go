package agentsecret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	PurposeCAPrivateKey            = "agent_certificate_authority.private_key"
	ConfigurationSecretSettingsKey = "__vogoServerSecretSettings"
)

type Envelope struct {
	Version    int    `json:"version"`
	Algorithm  string `json:"algorithm"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func Encrypt(key []byte, tenantID string, entityID int64, purpose string, plaintext []byte) (Envelope, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return Envelope{}, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return Envelope{}, fmt.Errorf("generate Agent secret nonce: %w", err)
	}
	ciphertext := aead.Seal(nil, nonce, plaintext, additionalData(tenantID, entityID, purpose))
	return Envelope{
		Version: 1, Algorithm: "AES-GCM",
		Nonce:      base64.RawStdEncoding.EncodeToString(nonce),
		Ciphertext: base64.RawStdEncoding.EncodeToString(ciphertext),
	}, nil
}

func Decrypt(key []byte, tenantID string, entityID int64, purpose string, envelope Envelope) ([]byte, error) {
	if envelope.Version != 1 || envelope.Algorithm != "AES-GCM" || envelope.Nonce == "" || envelope.Ciphertext == "" {
		return nil, fmt.Errorf("unsupported Agent secret envelope")
	}
	nonce, err := base64.RawStdEncoding.DecodeString(envelope.Nonce)
	if err != nil {
		return nil, fmt.Errorf("invalid Agent secret nonce")
	}
	ciphertext, err := base64.RawStdEncoding.DecodeString(envelope.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("invalid Agent secret ciphertext")
	}
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != aead.NonceSize() {
		return nil, fmt.Errorf("invalid Agent secret nonce")
	}
	plaintext, err := aead.Open(nil, nonce, ciphertext, additionalData(tenantID, entityID, purpose))
	if err != nil {
		return nil, fmt.Errorf("decrypt Agent secret: authentication failed")
	}
	return plaintext, nil
}

func ValidateKey(key []byte) error {
	switch len(key) {
	case 16, 24, 32:
		return nil
	default:
		return fmt.Errorf("Agent Manager AES key must contain 16, 24, or 32 bytes")
	}
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if err := ValidateKey(key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("initialize Agent secret cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize Agent secret AEAD: %w", err)
	}
	return aead, nil
}

func additionalData(tenantID string, entityID int64, purpose string) []byte {
	return []byte("vogo:agent-manager:v1\x00" + strings.TrimSpace(tenantID) + "\x00" + strconv.FormatInt(entityID, 10) + "\x00" + purpose)
}
