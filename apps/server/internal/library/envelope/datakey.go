package envelope

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"

	"golang.org/x/sync/singleflight"

	"vogo/internal/library/kms"
)

// dataKey 是一把明文数据密钥；wrapped 是用当前主密钥加密后的样子，只有正在用来加密的数据密钥才有。
type dataKey struct {
	id      []byte
	key     []byte
	wrapped []wrappedKey
	created time.Time
	uses    int64
}

// cacheEntry 是解密缓存里的一把数据密钥。
type cacheEntry struct {
	key     []byte
	loaded  time.Time
	expires time.Time
}

// keyStore 管理本进程正在用来加密的数据密钥（每把主密钥一把）和解密缓存。
type keyStore struct {
	mu      sync.Mutex
	current map[string]*dataKey
	cache   map[string]*cacheEntry
	group   singleflight.Group
	now     func() time.Time
}

var store = newKeyStore()

// kmsEncrypt、kmsDecrypt 调用云 KMS；测试里替换成本地实现。
var (
	kmsEncrypt = kms.Encrypt
	kmsDecrypt = kms.DecryptPlatform
)

func newKeyStore() *keyStore {
	return &keyStore{current: map[string]*dataKey{}, cache: map[string]*cacheEntry{}, now: time.Now}
}

// encryptionKey 取本进程当前用来加密的数据密钥；没有、用满时长或次数时生成新的，并用主密钥加密。
func (s *keyStore) encryptionKey(ctx context.Context, settings Settings, master MasterKeyConfig) (*dataKey, error) {
	ref := master.ref()
	s.mu.Lock()
	key := s.current[ref]
	if key != nil && s.now().Sub(key.created) < time.Duration(settings.ReuseSeconds)*time.Second && key.uses < settings.MaxUses {
		key.uses++
		s.mu.Unlock()
		return key, nil
	}
	s.mu.Unlock()
	value, err, _ := s.group.Do("encrypt:"+ref, func() (any, error) {
		s.mu.Lock()
		if existing := s.current[ref]; existing != nil && existing != key {
			s.mu.Unlock()
			return existing, nil
		}
		s.mu.Unlock()
		fresh, err := newDataKey(ctx, master)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if old := s.current[ref]; old != nil {
			s.putLocked(old.id, old.key, settings)
		}
		s.current[ref] = fresh
		return fresh, nil
	})
	if err != nil {
		return nil, err
	}
	key = value.(*dataKey)
	s.mu.Lock()
	key.uses++
	s.mu.Unlock()
	return key, nil
}

// newDataKey 在本地生成数据密钥和编号，用主密钥加密。
func newDataKey(ctx context.Context, master MasterKeyConfig) (*dataKey, error) {
	key := &dataKey{id: make([]byte, dataKeyIDSize), key: make([]byte, dataKeySize), created: time.Now()}
	if _, err := rand.Read(key.id); err != nil {
		return nil, err
	}
	if _, err := rand.Read(key.key); err != nil {
		return nil, err
	}
	wrapped, err := wrapDataKey(ctx, master, key.key, key.id)
	if err != nil {
		return nil, err
	}
	key.wrapped = []wrappedKey{wrapped}
	return key, nil
}

// wrapDataKey 用一把主密钥加密数据密钥。KMS 收到的是 base64 文本（华为云要求明文是文本）。
func wrapDataKey(ctx context.Context, master MasterKeyConfig, plain, id []byte) (wrappedKey, error) {
	entry := master.envelopeKey()
	if master.Mode == ModeLocal {
		local, ok := localKeyByFingerprint(ctx, master.Fingerprint)
		if !ok {
			return wrappedKey{}, gerror.Wrapf(ErrLocalKeyNotFound, "%s", master.Fingerprint)
		}
		wrapped, err := localWrap(local.key, plain, id)
		entry.Wrapped = wrapped
		return entry, err
	}
	wrapped, err := kmsEncrypt(ctx, master.kmsConfig(), []byte(base64.StdEncoding.EncodeToString(plain)))
	if err != nil {
		return wrappedKey{}, err
	}
	entry.Wrapped = wrapped
	return entry, nil
}

// decryptionKey 按编号找数据密钥：先看正在用来加密的，再看解密缓存，都没有就用信封里能用的主密钥解开。
func (s *keyStore) decryptionKey(ctx context.Context, settings Settings, envelope sealed) ([]byte, error) {
	id := hex.EncodeToString(envelope.DataKeyID)
	if key := s.lookup(id, settings); key != nil {
		return key, nil
	}
	value, err, _ := s.group.Do("decrypt:"+id, func() (any, error) {
		if key := s.lookup(id, settings); key != nil {
			return key, nil
		}
		key, err := unwrapDataKey(ctx, settings, envelope)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.putLocked(envelope.DataKeyID, key, settings)
		s.mu.Unlock()
		return key, nil
	})
	if err != nil {
		return nil, err
	}
	return value.([]byte), nil
}

// lookup 查数据密钥，命中解密缓存时延长过期时间：每用一次加 CacheExtendSeconds，从解开起最长 CacheMaxAgeSeconds。
func (s *keyStore) lookup(id string, settings Settings) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range s.current {
		if hex.EncodeToString(key.id) == id {
			return key.key
		}
	}
	entry := s.cache[id]
	if entry == nil {
		return nil
	}
	now := s.now()
	if !now.Before(entry.expires) {
		delete(s.cache, id)
		return nil
	}
	extended := entry.expires.Add(time.Duration(settings.CacheExtendSeconds) * time.Second)
	if limit := entry.loaded.Add(time.Duration(settings.CacheMaxAgeSeconds) * time.Second); extended.After(limit) {
		extended = limit
	}
	entry.expires = extended
	return entry.key
}

// putLocked 放进解密缓存；满了先淘汰最早到期的。调用方持锁。
func (s *keyStore) putLocked(id, key []byte, settings Settings) {
	now := s.now()
	name := hex.EncodeToString(id)
	if _, exists := s.cache[name]; !exists && len(s.cache) >= settings.CacheMaxEntries {
		var oldest string
		for candidate, entry := range s.cache {
			if oldest == "" || entry.expires.Before(s.cache[oldest].expires) {
				oldest = candidate
			}
		}
		delete(s.cache, oldest)
	}
	expires := now.Add(time.Duration(settings.CacheInitialSeconds) * time.Second)
	if limit := now.Add(time.Duration(settings.CacheMaxAgeSeconds) * time.Second); expires.After(limit) {
		expires = limit
	}
	s.cache[name] = &cacheEntry{key: key, loaded: now, expires: expires}
}

// unwrapDataKey 依次尝试信封里的各把主密钥，第一把能解开的就用。
func unwrapDataKey(ctx context.Context, settings Settings, envelope sealed) ([]byte, error) {
	known := settings.History
	if settings.Current != nil {
		known = append([]MasterKeyConfig{*settings.Current}, known...)
	}
	var failures []error
	for _, entry := range envelope.Keys {
		key, err := unwrapOne(ctx, entry, envelope.DataKeyID, known)
		if err == nil {
			return key, nil
		}
		failures = append(failures, gerror.Wrapf(err, "%s", entry.Provider.Name()))
	}
	return nil, fmt.Errorf("%w: %w", ErrDataKeyUnavailable, errors.Join(failures...))
}

func unwrapOne(ctx context.Context, entry wrappedKey, id []byte, known []MasterKeyConfig) ([]byte, error) {
	if entry.WrapAlgorithm != WrapDefault {
		return nil, gerror.Newf("unsupported wrap algorithm %d", uint64(entry.WrapAlgorithm))
	}
	if entry.Provider == ProviderLocal {
		local, ok := localKeyByFingerprint(ctx, hex.EncodeToString(entry.Fingerprint))
		if !ok {
			return nil, gerror.Wrapf(ErrLocalKeyNotFound, "%s", hex.EncodeToString(entry.Fingerprint))
		}
		return localUnwrap(local.key, entry.Wrapped, id)
	}
	if _, ok := providerNames[entry.Provider]; !ok {
		return nil, gerror.Newf("unsupported master key provider %d", uint64(entry.Provider))
	}
	config, ok := kmsConfigFromEnvelope(entry, known)
	if !ok {
		return nil, ErrDataKeyUnavailable
	}
	text, err := kmsDecrypt(ctx, config, entry.Wrapped)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(string(text))
	if err != nil || len(key) != dataKeySize {
		return nil, errMalformed
	}
	return key, nil
}

// reset 清空本进程的数据密钥和缓存（主密钥换了以后，旧的当前数据密钥不再用于加密）。
func (s *keyStore) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = map[string]*dataKey{}
	s.cache = map[string]*cacheEntry{}
}
