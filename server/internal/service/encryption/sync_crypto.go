package encryption

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
)

// syncKDFInfo 是把 ML-KEM 共享密钥派生成 AES 密钥时的用途标签。
const syncKDFInfo = "vogo:master-key-sync:v1"

var errSealedKeyInvalid = errors.New("sealed master key is malformed")

// syncBinding 是一次同步里一份密文的归属：哪次请求、发给哪个 Server 进程、是哪把主密钥。它是 AES-GCM 的附加数据，
// 密文换到别的请求、别的进程或别的指纹上都解不开。
type syncBinding struct {
	RequestID   string
	NodeID      int64
	InstanceID  string
	Fingerprint string
}

func (b syncBinding) bytes() []byte {
	return []byte(syncKDFInfo + "\x00" + b.RequestID + "\x00" + strconv.FormatInt(b.NodeID, 10) + "\x00" + b.InstanceID + "\x00" + b.Fingerprint)
}

// sealedKey 是用目标进程的封装公钥加密后的一把主密钥（各字段 base64）。
type sealedKey struct {
	Encapsulated string `json:"encapsulated"`
	Nonce        string `json:"nonce"`
	Ciphertext   string `json:"ciphertext"`
}

// sealForNode 用目标进程的 ML-KEM-1024 封装公钥加密一把主密钥：封装出 32 字节共享密钥，HKDF-SHA256 派生 AES-256-GCM 密钥，
// 附加数据是 binding。只有持有对应解封私钥的那个进程能解开。
func sealForNode(publicKey string, masterKey []byte, binding syncBinding) (sealedKey, error) {
	raw, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil {
		return sealedKey{}, err
	}
	encapsulationKey, err := mlkem.NewEncapsulationKey1024(raw)
	if err != nil {
		return sealedKey{}, err
	}
	shared, encapsulated := encapsulationKey.Encapsulate()
	defer clear(shared)
	aead, err := syncAEAD(shared, binding)
	if err != nil {
		return sealedKey{}, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return sealedKey{}, err
	}
	ciphertext := aead.Seal(nil, nonce, masterKey, binding.bytes())
	return sealedKey{Encapsulated: base64.StdEncoding.EncodeToString(encapsulated), Nonce: base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext)}, nil
}

// openForNode 用本进程的解封私钥解开 sealForNode 的结果；binding 不符、密文被改过时报错。
func openForNode(privateKey *mlkem.DecapsulationKey1024, sealed sealedKey, binding syncBinding) ([]byte, error) {
	encapsulated, err1 := base64.StdEncoding.DecodeString(sealed.Encapsulated)
	nonce, err2 := base64.StdEncoding.DecodeString(sealed.Nonce)
	ciphertext, err3 := base64.StdEncoding.DecodeString(sealed.Ciphertext)
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, errSealedKeyInvalid
	}
	shared, err := privateKey.Decapsulate(encapsulated)
	if err != nil {
		return nil, errSealedKeyInvalid
	}
	defer clear(shared)
	aead, err := syncAEAD(shared, binding)
	if err != nil {
		return nil, err
	}
	if len(nonce) != aead.NonceSize() {
		return nil, errSealedKeyInvalid
	}
	return aead.Open(nil, nonce, ciphertext, binding.bytes())
}

func syncAEAD(shared []byte, binding syncBinding) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, shared, nil, string(binding.bytes()), 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
