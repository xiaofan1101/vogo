package jobcenter

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

const (
	AgentTokenPrefix   = "vja_"
	TriggerTokenPrefix = "vjt_"
)

type Credential struct {
	TokenID    string
	Token      string
	SecretHash string
}

func GenerateCredential(prefix string) (Credential, error) {
	if prefix != AgentTokenPrefix && prefix != TriggerTokenPrefix {
		return Credential{}, inputError("不支持的凭证类型")
	}
	idBytes := make([]byte, 12)
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(idBytes); err != nil {
		return Credential{}, err
	}
	if _, err := rand.Read(secretBytes); err != nil {
		return Credential{}, err
	}
	tokenID := hex.EncodeToString(idBytes)
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	token := prefix + tokenID + "." + secret
	return Credential{TokenID: tokenID, Token: token, SecretHash: CredentialHash(token)}, nil
}

func ParseCredentialID(token, prefix string) (string, error) {
	token = strings.TrimSpace(token)
	if prefix != AgentTokenPrefix && prefix != TriggerTokenPrefix {
		return "", credentialError("不支持的凭证类型")
	}
	if !strings.HasPrefix(token, prefix) {
		return "", credentialError("凭证类型无效")
	}
	parts := strings.Split(strings.TrimPrefix(token, prefix), ".")
	if len(parts) != 2 || len(parts[0]) != 24 || parts[1] == "" {
		return "", credentialError("凭证格式无效")
	}
	if _, err := hex.DecodeString(parts[0]); err != nil {
		return "", credentialError("凭证格式无效")
	}
	if _, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil {
		return "", credentialError("凭证格式无效")
	}
	return parts[0], nil
}

func CredentialHash(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func VerifyCredential(token, expectedHash string) bool {
	actual, actualErr := hex.DecodeString(CredentialHash(token))
	expected, expectedErr := hex.DecodeString(strings.TrimSpace(expectedHash))
	if actualErr != nil || expectedErr != nil || len(actual) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
