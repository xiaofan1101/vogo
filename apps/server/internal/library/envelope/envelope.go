// Package envelope 是系统里所有存储加密的唯一入口：信封加密。
//
// 本进程在本地生成数据密钥，用它加密业务数据；数据密钥再用主密钥（外部 KMS 或本地主密钥文件）加密，
// 两者一起装进信封。数据密钥复用一段时间后换新，解开过的数据密钥按编号缓存。
// 业务数据加密时绑定租户、对象编号和用途，换到别的记录上解不开。设计见
// docs/vogo/design/2026-12-06-envelope-encryption.md。
package envelope

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
)

// JSONKey 是 JSON 对象里装信封的键：jsonb 列存 {"$vogoEncrypted": "vogo:e1:..."}。
const JSONKey = "$vogoEncrypted"

var (
	// ErrMasterKeyMissing 表示还没配置加密主密钥，需要加密或签名的功能不可用。
	ErrMasterKeyMissing = inputerror.Invalid("encryption.master_key_missing")
	// ErrDataKeyUnavailable 表示信封里的主密钥都用不了（KMS 不可达、没有权限或本地主密钥文件缺失）。
	ErrDataKeyUnavailable = errors.New("no master key in the envelope can decrypt its data key")
	// ErrLocalKeyNotFound 表示本节点没有指纹对应的本地主密钥文件。
	ErrLocalKeyNotFound = errors.New("local master key not found on this node")
	// ErrUnsupported 表示信封的算法不认识。
	ErrUnsupported = errors.New("unsupported envelope algorithm")
	// ErrMalformed 表示不是信封或信封损坏。
	ErrMalformed = errMalformed
)

// Binding 是密文绑定的对象：同一份密文换了租户、对象编号或用途就解不开。
type Binding struct {
	TenantID string
	EntityID int64
	Purpose  string
}

func (b Binding) aad(algorithm Algorithm, dataKeyID []byte) []byte {
	return fmt.Appendf(nil, "vogo:e1\x00%d\x00%x\x00%s\x00%s\x00%s", uint64(algorithm), dataKeyID, b.TenantID,
		strconv.FormatInt(b.EntityID, 10), b.Purpose)
}

// Encrypt 加密一段数据，返回信封字符串。
func Encrypt(ctx context.Context, plaintext []byte, binding Binding) (string, error) {
	settings, err := currentSettings(ctx)
	if err != nil {
		return "", err
	}
	return encryptWith(ctx, settings, plaintext, binding)
}

// EncryptWith 用给定的配置加密（后台保存主密钥前自检、生成签名密钥用）。
func EncryptWith(ctx context.Context, settings Settings, plaintext []byte, binding Binding) (string, error) {
	return encryptWith(ctx, settings.withDefaults(), plaintext, binding)
}

func encryptWith(ctx context.Context, settings Settings, plaintext []byte, binding Binding) (string, error) {
	if settings.Current == nil {
		warnMissing(ctx, binding.Purpose)
		return "", ErrMasterKeyMissing
	}
	key, err := store.encryptionKey(ctx, settings, *settings.Current)
	if err != nil {
		return "", err
	}
	aead, err := newGCM(key.key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, nonceSize)
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	envelope := sealed{Algorithm: AlgorithmAES256GCM, DataKeyID: key.id, Keys: key.wrapped, Nonce: nonce}
	envelope.Ciphertext = aead.Seal(nil, nonce, plaintext, binding.aad(envelope.Algorithm, key.id))
	return envelope.encode(), nil
}

// Decrypt 解开信封。信封被改动、绑定的对象不对或主密钥都用不了时返回错误，不返回任何部分明文。
func Decrypt(ctx context.Context, value string, binding Binding) ([]byte, error) {
	settings, err := currentSettings(ctx)
	if err != nil {
		return nil, err
	}
	return DecryptWith(ctx, settings, value, binding)
}

// DecryptWith 用给定的配置解开信封。
func DecryptWith(ctx context.Context, settings Settings, value string, binding Binding) ([]byte, error) {
	envelope, err := parse(value)
	if err != nil {
		return nil, err
	}
	if envelope.Algorithm != AlgorithmAES256GCM {
		return nil, gerror.Wrapf(ErrUnsupported, "%d", uint64(envelope.Algorithm))
	}
	key, err := store.decryptionKey(ctx, settings.withDefaults(), envelope)
	if err != nil {
		return nil, err
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, envelope.Nonce, envelope.Ciphertext, binding.aad(envelope.Algorithm, envelope.DataKeyID))
	if err != nil {
		return nil, errMalformed
	}
	return plain, nil
}

// EncryptText 加密一段文本。
func EncryptText(ctx context.Context, tenantID string, entityID int64, purpose, value string) (string, error) {
	return Encrypt(ctx, []byte(value), Binding{TenantID: tenantID, EntityID: entityID, Purpose: purpose})
}

// DecryptText 解开 EncryptText 得到的信封。
func DecryptText(ctx context.Context, tenantID string, entityID int64, purpose, value string) (string, error) {
	plain, err := Decrypt(ctx, value, Binding{TenantID: tenantID, EntityID: entityID, Purpose: purpose})
	return string(plain), err
}

// EncryptJSONObject 加密一个 JSON 对象，结果是 {"$vogoEncrypted": "vogo:e1:..."}，可以直接存进 jsonb 列。
func EncryptJSONObject(ctx context.Context, tenantID string, entityID int64, purpose string, value map[string]any) (map[string]any, error) {
	if value == nil {
		value = map[string]any{}
	}
	plain, err := json.Marshal(value)
	if err != nil {
		return nil, gerror.Wrap(err, "encode encrypted object")
	}
	sealedValue, err := Encrypt(ctx, plain, Binding{TenantID: tenantID, EntityID: entityID, Purpose: purpose})
	if err != nil {
		return nil, err
	}
	return map[string]any{JSONKey: sealedValue}, nil
}

// DecryptJSONObject 解开 EncryptJSONObject 的结果；不是这种结构时返回 ErrMalformed。
func DecryptJSONObject(ctx context.Context, tenantID string, entityID int64, purpose string, value map[string]any) (map[string]any, error) {
	sealedValue, ok := JSONEnvelope(value)
	if !ok {
		return nil, ErrMalformed
	}
	plain, err := Decrypt(ctx, sealedValue, Binding{TenantID: tenantID, EntityID: entityID, Purpose: purpose})
	if err != nil {
		return nil, err
	}
	var result map[string]any
	if err = json.Unmarshal(plain, &result); err != nil || result == nil {
		return nil, ErrMalformed
	}
	return result, nil
}

// JSONEnvelope 取出 JSON 对象里装的信封。
func JSONEnvelope(value map[string]any) (string, bool) {
	if len(value) != 1 {
		return "", false
	}
	sealedValue, ok := value[JSONKey].(string)
	return sealedValue, ok && IsEnvelope(sealedValue)
}

// Configured 表示已经配置了加密主密钥。
func Configured(ctx context.Context) bool {
	settings, err := currentSettings(ctx)
	return err == nil && settings.Current != nil
}

// missingWarnings 记录各用途上次打「未配置主密钥」日志的时间，同一用途 1 分钟内只打一次。
var (
	missingMu       sync.Mutex
	missingWarnings = map[string]time.Time{}
)

const missingWarningInterval = time.Minute

func warnMissing(ctx context.Context, purpose string) {
	missingMu.Lock()
	last, seen := missingWarnings[purpose]
	if seen && time.Since(last) < missingWarningInterval {
		missingMu.Unlock()
		return
	}
	missingWarnings[purpose] = time.Now()
	missingMu.Unlock()
	g.Log().Warningf(ctx, "未配置加密主密钥，已拦截需要加密的操作 purpose=%s", purpose)
}
