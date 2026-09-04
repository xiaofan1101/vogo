package jobpayload

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

const (
	PurposeJobHandlerParams             = "job_definition.handler_params"
	PurposeExecutionHandlerParams       = "job_execution.definition_snapshot.handler_params"
	PurposeTriggerParams                = "job_execution.trigger_params"
	PurposeAlertRuleReceiver            = "job_alert_rule.receivers"
	PurposeAlertEventReceiver           = "job_alert_event.receiver"
	PurposeMonitorAlertRuleReceiver     = "monitor_alert_rule.receivers"
	PurposeMonitorAlertDeliveryReceiver = "monitor_alert_delivery.receiver"
	PurposeSMSSendReceiver              = "sms_send_log.receiver"

	jsonEnvelopeKey = "$vogoEncrypted"
	textPrefix      = "vogo:aesgcm:v1:"
)

type envelope struct {
	Version    int    `json:"version"`
	Algorithm  string `json:"algorithm"`
	KeyID      string `json:"keyId,omitempty"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func Key(ctx context.Context) ([]byte, error) {
	keyring, err := resolveKeyring(ctx)
	if err != nil {
		return nil, err
	}
	registerKeyring(keyring)
	return append([]byte(nil), keyring.Primary...), nil
}

func EncryptJSONObject(key []byte, tenantID string, entityID int64, purpose string, value map[string]any) (map[string]any, error) {
	plain, err := canonicalJSON(normalizeJSONObject(value))
	if err != nil {
		return nil, fmt.Errorf("encode job payload: %w", err)
	}
	sealed, err := seal(key, aad(tenantID, entityID, purpose), plain)
	if err != nil {
		return nil, err
	}
	sealed.KeyID = registeredKeyring(key).PrimaryID
	return map[string]any{jsonEnvelopeKey: sealed}, nil
}

func DecryptJSONObject(key []byte, tenantID string, entityID int64, purpose string, value map[string]any) (map[string]any, bool, error) {
	result, encrypted, _, err := decryptJSONObject(key, tenantID, entityID, purpose, value)
	return result, encrypted, err
}

func decryptJSONObject(key []byte, tenantID string, entityID int64, purpose string, value map[string]any) (map[string]any, bool, bool, error) {
	value = normalizeJSONObject(value)
	rawEnvelope, encrypted := value[jsonEnvelopeKey]
	if !encrypted {
		return value, false, false, nil
	}
	envelopeRaw, err := canonicalJSON(rawEnvelope)
	if err != nil {
		return nil, true, false, fmt.Errorf("encode job payload envelope: %w", err)
	}
	var stored envelope
	if err = json.Unmarshal(envelopeRaw, &stored); err != nil {
		return nil, true, false, fmt.Errorf("invalid job payload envelope")
	}
	plain, needsRotation, err := openWithKeyring(registeredKeyring(key), aad(tenantID, entityID, purpose), stored)
	if err != nil {
		return nil, true, false, err
	}
	var result map[string]any
	if err = json.Unmarshal(plain, &result); err != nil || result == nil {
		return nil, true, false, fmt.Errorf("invalid decrypted job payload")
	}
	return result, true, needsRotation, nil
}

func EnsureJSONObjectEncrypted(key []byte, tenantID string, entityID int64, purpose string, value map[string]any) (map[string]any, bool, error) {
	plain, encrypted, needsRotation, err := decryptJSONObject(key, tenantID, entityID, purpose, value)
	if err != nil {
		return nil, false, err
	}
	if encrypted && !needsRotation {
		return value, false, nil
	}
	result, err := EncryptJSONObject(key, tenantID, entityID, purpose, plain)
	return result, err == nil, err
}

func EncryptText(key []byte, tenantID string, entityID int64, purpose, value string) (string, error) {
	sealed, err := seal(key, aad(tenantID, entityID, purpose), []byte(value))
	if err != nil {
		return "", err
	}
	sealed.KeyID = registeredKeyring(key).PrimaryID
	raw, err := json.Marshal(sealed)
	if err != nil {
		return "", fmt.Errorf("encode job text envelope: %w", err)
	}
	return textPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func DecryptText(key []byte, tenantID string, entityID int64, purpose, value string) (string, bool, error) {
	result, encrypted, _, err := decryptText(key, tenantID, entityID, purpose, value)
	return result, encrypted, err
}

func decryptText(key []byte, tenantID string, entityID int64, purpose, value string) (string, bool, bool, error) {
	if !strings.HasPrefix(value, textPrefix) {
		return value, false, false, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(value, textPrefix))
	if err != nil {
		return "", true, false, fmt.Errorf("invalid job text envelope")
	}
	var stored envelope
	if err = json.Unmarshal(raw, &stored); err != nil {
		return "", true, false, fmt.Errorf("invalid job text envelope")
	}
	plain, needsRotation, err := openWithKeyring(registeredKeyring(key), aad(tenantID, entityID, purpose), stored)
	if err != nil {
		return "", true, false, err
	}
	return string(plain), true, needsRotation, nil
}

func EnsureTextEncrypted(key []byte, tenantID string, entityID int64, purpose, value string) (string, bool, error) {
	plain, encrypted, needsRotation, err := decryptText(key, tenantID, entityID, purpose, value)
	if err != nil {
		return "", false, err
	}
	if encrypted && !needsRotation {
		return value, false, nil
	}
	result, err := EncryptText(key, tenantID, entityID, purpose, plain)
	return result, err == nil, err
}

func AlertReceiverFingerprint(key []byte, tenantID string, ruleID int64, channel, receiver string) (string, error) {
	if err := validateKey(key); err != nil {
		return "", err
	}
	canonical := strings.TrimSpace(receiver)
	if strings.EqualFold(strings.TrimSpace(channel), "email") {
		canonical = strings.ToLower(canonical)
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("vogo:job-center:alert-receiver:v1\x00" + tenantID + "\x00" + strconv.FormatInt(ruleID, 10) + "\x00" + strings.TrimSpace(channel) + "\x00" + canonical))
	return fmt.Sprintf("%x", mac.Sum(nil)), nil
}

func seal(key, additionalData, plain []byte) (envelope, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return envelope{}, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return envelope{}, fmt.Errorf("generate job payload nonce: %w", err)
	}
	ciphertext := aead.Seal(nil, nonce, plain, additionalData)
	return envelope{
		Version: 1, Algorithm: "AES-GCM",
		Nonce: base64.RawStdEncoding.EncodeToString(nonce), Ciphertext: base64.RawStdEncoding.EncodeToString(ciphertext),
	}, nil
}

func open(key, additionalData []byte, stored envelope) ([]byte, error) {
	if stored.Version != 1 || stored.Algorithm != "AES-GCM" || stored.Nonce == "" || stored.Ciphertext == "" {
		return nil, fmt.Errorf("unsupported job payload envelope")
	}
	nonce, err := base64.RawStdEncoding.DecodeString(stored.Nonce)
	if err != nil {
		return nil, fmt.Errorf("invalid job payload nonce")
	}
	ciphertext, err := base64.RawStdEncoding.DecodeString(stored.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("invalid job payload ciphertext")
	}
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != aead.NonceSize() {
		return nil, fmt.Errorf("invalid job payload nonce")
	}
	plain, err := aead.Open(nil, nonce, ciphertext, additionalData)
	if err != nil {
		return nil, fmt.Errorf("decrypt job payload: authentication failed")
	}
	return plain, nil
}

func openWithKeyring(keyring Keyring, additionalData []byte, stored envelope) ([]byte, bool, error) {
	if stored.KeyID != "" {
		key := keyring.Primary
		needsRotation := stored.KeyID != keyring.PrimaryID
		if needsRotation {
			var ok bool
			key, ok = keyring.Previous[stored.KeyID]
			if !ok {
				return nil, false, fmt.Errorf("job payload envelope references an unknown key version")
			}
		}
		plain, err := open(key, additionalData, stored)
		return plain, needsRotation, err
	}
	if plain, err := open(keyring.Primary, additionalData, stored); err == nil {
		return plain, keyring.PrimaryID != "", nil
	}
	ids := make([]string, 0, len(keyring.Previous))
	for id := range keyring.Previous {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if plain, err := open(keyring.Previous[id], additionalData, stored); err == nil {
			return plain, true, nil
		}
	}
	return nil, false, fmt.Errorf("decrypt job payload: authentication failed")
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if err := validateKey(key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("initialize job payload cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize job payload AEAD: %w", err)
	}
	return aead, nil
}

func validateKey(key []byte) error {
	switch len(key) {
	case 16, 24, 32:
		return nil
	default:
		return fmt.Errorf("job payload AES key must contain 16, 24, or 32 bytes")
	}
}

func aad(tenantID string, entityID int64, purpose string) []byte {
	return []byte("vogo:job-center:v1\x00" + tenantID + "\x00" + strconv.FormatInt(entityID, 10) + "\x00" + purpose)
}

func normalizeJSONObject(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

func canonicalJSON(value any) ([]byte, error) {
	return json.Marshal(value)
}
