package accountmfa

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// secretPrefix 标识 admin_user.mfa_secret 里的密文格式，便于以后换算法时区分。
const secretPrefix = "vogo:mfa:aesgcm:v1:"

// ErrSecretUnreadable 表示密文无法解密：密钥丢失、被换掉，或密文被搬到了别的账号。
var ErrSecretUnreadable = errors.New("二次验证密钥无法解密")

type envelope struct {
	KeyID      string `json:"k"`
	Nonce      string `json:"n"`
	Ciphertext string `json:"c"`
}

// EncryptSecret 用主密钥加密 TOTP 密钥。关联数据绑定租户和账号：复制到其他账号或其他租户的密文无法解密。
func EncryptSecret(keyring Keyring, tenantID string, userID int64, secret []byte) (string, error) {
	aead, err := newAEAD(keyring.Primary)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate MFA secret nonce: %w", err)
	}
	sealed := aead.Seal(nil, nonce, secret, secretAAD(tenantID, userID))
	raw, err := json.Marshal(envelope{
		KeyID:      keyring.PrimaryID,
		Nonce:      base64.RawStdEncoding.EncodeToString(nonce),
		Ciphertext: base64.RawStdEncoding.EncodeToString(sealed),
	})
	if err != nil {
		return "", fmt.Errorf("encode MFA secret envelope: %w", err)
	}
	return secretPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// DecryptSecret 解密 TOTP 密钥；needsRotation 表示密文用的是旧密钥，调用方可以在下次写入时改用主密钥。
func DecryptSecret(keyring Keyring, tenantID string, userID int64, stored string) (secret []byte, needsRotation bool, err error) {
	if !strings.HasPrefix(stored, secretPrefix) {
		return nil, false, ErrSecretUnreadable
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(stored, secretPrefix))
	if err != nil {
		return nil, false, ErrSecretUnreadable
	}
	var sealed envelope
	if err = json.Unmarshal(raw, &sealed); err != nil || sealed.KeyID == "" {
		return nil, false, ErrSecretUnreadable
	}
	key, ok := keyring.keyByID(sealed.KeyID)
	if !ok {
		return nil, false, ErrSecretUnreadable
	}
	nonce, nonceErr := base64.RawStdEncoding.DecodeString(sealed.Nonce)
	ciphertext, cipherErr := base64.RawStdEncoding.DecodeString(sealed.Ciphertext)
	if nonceErr != nil || cipherErr != nil {
		return nil, false, ErrSecretUnreadable
	}
	aead, err := newAEAD(key)
	if err != nil || len(nonce) != aead.NonceSize() {
		return nil, false, ErrSecretUnreadable
	}
	secret, err = aead.Open(nil, nonce, ciphertext, secretAAD(tenantID, userID))
	if err != nil {
		return nil, false, ErrSecretUnreadable
	}
	return secret, sealed.KeyID != keyring.PrimaryID, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if !validKeyLength(key) {
		return nil, fmt.Errorf("MFA AES key must contain 16, 24, or 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("initialize MFA cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

func secretAAD(tenantID string, userID int64) []byte {
	return []byte("vogo:account-mfa:secret:v1\x00" + tenantID + "\x00" + strconv.FormatInt(userID, 10))
}
