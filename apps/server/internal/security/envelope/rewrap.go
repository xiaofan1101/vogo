package envelope

import (
	"context"
	"encoding/hex"
	"sync"
)

// KeyRef 是信封里一把主密钥的标识，用于统计各主密钥还剩多少信封。
type KeyRef struct {
	Mode        string
	Provider    string
	Region      string
	KeyID       string
	Fingerprint string
}

// String 是 KeyRef 的唯一写法：local:<指纹> 或 <服务商>:<区域>:<密钥编号>。
func (r KeyRef) String() string {
	if r.Mode == ModeLocal {
		return "local:" + r.Fingerprint
	}
	return r.Provider + ":" + r.Region + ":" + r.KeyID
}

// Ref 返回主密钥配置在信封里的标识。
func (c MasterKeyConfig) Ref() KeyRef {
	return keyRef(c.envelopeKey())
}

func keyRef(key wrappedKey) KeyRef {
	if key.Provider == ProviderLocal {
		return KeyRef{Mode: ModeLocal, Fingerprint: hex.EncodeToString(key.Fingerprint)}
	}
	return KeyRef{Mode: ModeKMS, Provider: key.Provider.Name(), Region: key.Region, KeyID: key.KeyID}
}

// Inspect 返回信封里各把主密钥的标识，不解密。
func Inspect(value string) ([]KeyRef, error) {
	envelope, err := parse(value)
	if err != nil {
		return nil, err
	}
	refs := make([]KeyRef, 0, len(envelope.Keys))
	for _, key := range envelope.Keys {
		refs = append(refs, keyRef(key))
	}
	return refs, nil
}

// Rewrapper 把信封换成用当前主密钥加密数据密钥：只替换信封里的主密钥条目，业务密文不动，
// 不需要知道信封绑定的对象。同一把数据密钥只解开、加密一次。
type Rewrapper struct {
	settings Settings
	mu       sync.Mutex
	wrapped  map[string]wrappedKey
}

// NewRewrapper 按给定配置（含当前和历史主密钥）准备重新加密。
func NewRewrapper(settings Settings) *Rewrapper {
	return &Rewrapper{settings: settings.withDefaults(), wrapped: map[string]wrappedKey{}}
}

// Rewrap 返回改用当前主密钥的信封；已经只用当前主密钥时原样返回、changed 为 false。
func (r *Rewrapper) Rewrap(ctx context.Context, value string) (result string, changed bool, err error) {
	if r.settings.Current == nil {
		return "", false, ErrMasterKeyMissing
	}
	envelope, err := parse(value)
	if err != nil {
		return "", false, err
	}
	current := r.settings.Current.envelopeKey()
	if len(envelope.Keys) == 1 && sameKey(envelope.Keys[0], current) {
		return value, false, nil
	}
	id := hex.EncodeToString(envelope.DataKeyID)
	r.mu.Lock()
	entry, ok := r.wrapped[id]
	r.mu.Unlock()
	if !ok {
		plain, err := store.decryptionKey(ctx, r.settings, envelope)
		if err != nil {
			return "", false, err
		}
		entry, err = wrapDataKey(ctx, *r.settings.Current, plain, envelope.DataKeyID)
		if err != nil {
			return "", false, err
		}
		r.mu.Lock()
		r.wrapped[id] = entry
		r.mu.Unlock()
	}
	envelope.Keys = []wrappedKey{entry}
	return envelope.encode(), true, nil
}
