package agentsecret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

const (
	PurposeCAPrivateKey            = "agent_certificate_authority.private_key"
	PurposeGatewayTLSPrivateKey    = "agent_manager.gateway_tls.private_key"
	ConfigurationSecretSettingsKey = "__vogoServerSecretSettings"
)

type Envelope struct {
	Version    int    `json:"version"`
	Algorithm  string `json:"algorithm"`
	KeyID      string `json:"keyId,omitempty"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

type Keyring struct {
	PrimaryID string
	Primary   []byte
	Previous  map[string][]byte
}

func Encrypt(key []byte, tenantID string, entityID int64, purpose string, plaintext []byte) (Envelope, error) {
	return encrypt(key, "", tenantID, entityID, purpose, plaintext)
}

func EncryptWithKeyring(keyring Keyring, tenantID string, entityID int64, purpose string, plaintext []byte) (Envelope, error) {
	if err := validateKeyring(keyring); err != nil {
		return Envelope{}, err
	}
	return encrypt(keyring.Primary, keyring.PrimaryID, tenantID, entityID, purpose, plaintext)
}

func encrypt(key []byte, keyID, tenantID string, entityID int64, purpose string, plaintext []byte) (Envelope, error) {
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
		Version: 1, Algorithm: "AES-GCM", KeyID: keyID,
		Nonce:      base64.RawStdEncoding.EncodeToString(nonce),
		Ciphertext: base64.RawStdEncoding.EncodeToString(ciphertext),
	}, nil
}

func DecryptWithKeyring(keyring Keyring, tenantID string, entityID int64, purpose string, envelope Envelope) ([]byte, bool, error) {
	if err := validateKeyring(keyring); err != nil {
		return nil, false, err
	}
	if envelope.KeyID != "" {
		key := keyring.Primary
		needsRotation := envelope.KeyID != keyring.PrimaryID
		if needsRotation {
			var ok bool
			key, ok = keyring.Previous[envelope.KeyID]
			if !ok {
				return nil, false, fmt.Errorf("Agent secret envelope references an unknown key version")
			}
		}
		plaintext, err := Decrypt(key, tenantID, entityID, purpose, envelope)
		return plaintext, needsRotation, err
	}

	if plaintext, err := Decrypt(keyring.Primary, tenantID, entityID, purpose, envelope); err == nil {
		return plaintext, true, nil
	}
	ids := make([]string, 0, len(keyring.Previous))
	for id := range keyring.Previous {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if plaintext, err := Decrypt(keyring.Previous[id], tenantID, entityID, purpose, envelope); err == nil {
			return plaintext, true, nil
		}
	}
	return nil, false, fmt.Errorf("decrypt Agent secret: authentication failed")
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

func validateKeyring(keyring Keyring) error {
	if strings.TrimSpace(keyring.PrimaryID) == "" {
		return fmt.Errorf("Agent Manager AES primary key ID is required")
	}
	if err := ValidateKey(keyring.Primary); err != nil {
		return err
	}
	for id, key := range keyring.Previous {
		if strings.TrimSpace(id) == "" || id == keyring.PrimaryID {
			return fmt.Errorf("Agent Manager AES previous key ID is invalid")
		}
		if err := ValidateKey(key); err != nil {
			return err
		}
	}
	return nil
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
