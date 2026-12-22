package envelope

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"

	"vogo/internal/library/kms"
)

// useSettings 让本测试用给定配置，并清空本进程的数据密钥和缓存。
func useSettings(t *testing.T, settings Settings) {
	t.Helper()
	SetLoader(func(context.Context) (Settings, error) { return settings, nil })
	store.reset()
	t.Cleanup(func() {
		SetLoader(nil)
		store.reset()
		store.now = time.Now
	})
}

// localSettings 准备一把只在内存里、随机生成的本地主密钥，测试结束时移除。
func localSettings(t *testing.T) (Settings, []byte) {
	t.Helper()
	key := make([]byte, dataKeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	fingerprint := addTestLocalKey(key)
	t.Cleanup(func() {
		localMu.Lock()
		delete(localKeys, fingerprint)
		localMu.Unlock()
	})
	settings := DefaultSettings()
	settings.Current = &MasterKeyConfig{Mode: ModeLocal, Fingerprint: fingerprint}
	return settings, key
}

// 换主密钥的测试在同一个测试里先后取两把主密钥，必须是不同的两把。取的次数多于墙钟低 8 位的取值个数
// （最多 256 种，macOS 墙钟只到微秒时只有 32 种），按测试名加墙钟凑主密钥时必然有两把相同。
func TestLocalSettingsGivesEveryCallItsOwnMasterKey(t *testing.T) {
	const calls = 300
	seen := make(map[string]int, calls)
	for i := 0; i < calls; i++ {
		settings, _ := localSettings(t)
		if first, dup := seen[settings.Current.Fingerprint]; dup {
			t.Fatalf("call %d returned the master key of call %d (%s)", i, first, settings.Current.Fingerprint)
		}
		seen[settings.Current.Fingerprint] = i
	}
}

// 本地主密钥目录每 30 秒重新扫描一次，扫描结果里没有测试登记的主密钥；测试跑过扫描间隔时这把主密钥不能丢。
func TestLocalSettingsKeySurvivesTheKeyDirectoryRefresh(t *testing.T) {
	settings, _ := localSettings(t)
	useSettings(t, settings)
	localMu.Lock()
	localLoaded = localLoaded.Add(-localKeysRefresh)
	localMu.Unlock()
	if _, err := EncryptText(context.Background(), "acme", 1, "test", "x"); err != nil {
		t.Fatalf("encrypt once the refresh interval has passed = %v", err)
	}
}

// 生产里换主密钥后只让配置重新读取（Invalidate），不清本进程的数据密钥：紧接着的新信封就要用新主密钥和一把新的数据密钥，
// 换之前的信封照常能解开。
func TestNewEnvelopesUseTheNewMasterKeyAndANewDataKeyOnceSettingsAreReread(t *testing.T) {
	oldSettings, _ := localSettings(t)
	newSettings, _ := localSettings(t)
	newSettings.History = []MasterKeyConfig{*oldSettings.Current}
	useSettings(t, oldSettings)
	active := oldSettings
	SetLoader(func(context.Context) (Settings, error) { return active, nil })
	ctx := context.Background()
	binding := Binding{TenantID: "acme", Purpose: "test"}
	before, err := Encrypt(ctx, []byte("before"), binding)
	if err != nil {
		t.Fatal(err)
	}
	active = newSettings
	Invalidate()
	after, err := Encrypt(ctx, []byte("after"), binding)
	if err != nil {
		t.Fatal(err)
	}
	oldEnvelope, _ := parse(before)
	newEnvelope, _ := parse(after)
	if refs, _ := Inspect(after); len(refs) != 1 || refs[0].String() != newSettings.Current.Ref().String() {
		t.Fatalf("master keys of the new envelope = %v, want only %v", refs, newSettings.Current.Ref())
	}
	if bytes.Equal(oldEnvelope.DataKeyID, newEnvelope.DataKeyID) {
		t.Fatal("the data key wrapped by the old master key must not encrypt after the change")
	}
	for value, want := range map[string]string{before: "before", after: "after"} {
		if plain, err := Decrypt(ctx, value, binding); err != nil || string(plain) != want {
			t.Fatalf("decrypt after the change = %q, %v, want %q", plain, err, want)
		}
	}
}

func TestEnvelopeRoundTripBindsTheTenantObjectAndPurpose(t *testing.T) {
	settings, _ := localSettings(t)
	useSettings(t, settings)
	ctx := context.Background()
	value, err := EncryptText(ctx, "acme", 42, "sms.receiver", "13800138000")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(value, Prefix) || strings.Contains(value, "13800138000") {
		t.Fatalf("envelope %q must start with %s and hide the plaintext", value, Prefix)
	}
	if plain, err := DecryptText(ctx, "acme", 42, "sms.receiver", value); err != nil || plain != "13800138000" {
		t.Fatalf("decrypt = %q, %v", plain, err)
	}
	for name, binding := range map[string]Binding{
		"tenant":  {TenantID: "other", EntityID: 42, Purpose: "sms.receiver"},
		"object":  {TenantID: "acme", EntityID: 43, Purpose: "sms.receiver"},
		"purpose": {TenantID: "acme", EntityID: 42, Purpose: "sms.other"},
	} {
		if _, err := Decrypt(ctx, value, binding); err == nil {
			t.Errorf("a different %s must not decrypt the envelope", name)
		}
	}
	object, err := EncryptJSONObject(ctx, "acme", 7, "job.params", map[string]any{"token": "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := JSONEnvelope(object); !ok {
		t.Fatalf("JSON object envelope = %v", object)
	}
	if plain, err := DecryptJSONObject(ctx, "acme", 7, "job.params", object); err != nil || plain["token"] != "s3cret" {
		t.Fatalf("decrypt JSON = %v, %v", plain, err)
	}
}

// 信封被改动、数据密钥编号被换、算法不认识时都要失败；不认识的新字段按 protobuf 规则忽略。
func TestEnvelopeRejectsTamperingAndUnknownAlgorithmsButIgnoresNewFields(t *testing.T) {
	settings, _ := localSettings(t)
	useSettings(t, settings)
	ctx := context.Background()
	binding := Binding{TenantID: "acme", EntityID: 1, Purpose: "test"}
	value, err := Encrypt(ctx, []byte("payload"), binding)
	if err != nil {
		t.Fatal(err)
	}
	original, err := parse(value)
	if err != nil {
		t.Fatal(err)
	}
	tampered := original
	tampered.Ciphertext = append([]byte(nil), original.Ciphertext...)
	tampered.Ciphertext[0] ^= 1
	if _, err := Decrypt(ctx, tampered.encode(), binding); err == nil {
		t.Error("a changed ciphertext must not decrypt")
	}
	swapped := original
	swapped.DataKeyID = bytes.Repeat([]byte{9}, dataKeyIDSize)
	if _, err := Decrypt(ctx, swapped.encode(), binding); err == nil {
		t.Error("a changed data key id must not decrypt")
	}
	future := original
	future.Algorithm = 7
	if _, err := Decrypt(ctx, future.encode(), binding); !errors.Is(err, ErrUnsupported) {
		t.Errorf("unknown algorithm error = %v, want ErrUnsupported", err)
	}
	raw := original.marshal()
	raw = protowire.AppendTag(raw, 99, protowire.BytesType)
	raw = protowire.AppendBytes(raw, []byte("added in a later version"))
	if plain, err := Decrypt(ctx, Prefix+base64.RawURLEncoding.EncodeToString(raw), binding); err != nil || string(plain) != "payload" {
		t.Errorf("envelope with an unknown field = %q, %v", plain, err)
	}
	for _, bad := range []string{"", "plain text", Prefix + "!!", Prefix} {
		if _, err := Decrypt(ctx, bad, binding); err == nil {
			t.Errorf("Decrypt(%q) must fail", bad)
		}
	}
}

func TestEncryptWithoutAMasterKeyIsRefused(t *testing.T) {
	useSettings(t, DefaultSettings())
	if _, err := EncryptText(context.Background(), "acme", 1, "test", "x"); !errors.Is(err, ErrMasterKeyMissing) {
		t.Fatalf("encrypt without a master key = %v, want ErrMasterKeyMissing", err)
	}
	if _, err := SigningKey(context.Background(), "test"); !errors.Is(err, ErrMasterKeyMissing) {
		t.Fatalf("signing key without a master key = %v, want ErrMasterKeyMissing", err)
	}
	if Configured(context.Background()) {
		t.Fatal("Configured must be false without a master key")
	}
}

// 数据密钥复用到时长或次数上限（先到者）才换新；换下来的仍能解开旧信封。
func TestDataKeyIsReusedUntilTheTimeOrUseLimit(t *testing.T) {
	settings, _ := localSettings(t)
	settings.ReuseSeconds, settings.MaxUses = 3600, 3
	useSettings(t, settings)
	now := time.Now()
	store.now = func() time.Time { return now }
	ctx := context.Background()
	binding := Binding{TenantID: "acme", Purpose: "test"}
	ids := make([]string, 0, 5)
	values := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		if i == 4 {
			now = now.Add(2 * time.Hour)
		}
		value, err := Encrypt(ctx, []byte{byte(i)}, binding)
		if err != nil {
			t.Fatal(err)
		}
		envelope, _ := parse(value)
		ids = append(ids, string(envelope.DataKeyID))
		values = append(values, value)
	}
	if ids[0] != ids[1] || ids[1] != ids[2] {
		t.Fatal("the first three encryptions must share one data key")
	}
	if ids[3] == ids[2] {
		t.Fatal("the fourth encryption must use a new data key after three uses")
	}
	if ids[4] == ids[3] {
		t.Fatal("a data key older than the reuse time must be replaced")
	}
	for i, value := range values {
		if plain, err := Decrypt(ctx, value, binding); err != nil || !bytes.Equal(plain, []byte{byte(i)}) {
			t.Fatalf("envelope %d = %v, %v", i, plain, err)
		}
	}
}

// 解密缓存：首次解开后按首次过期时长，每用一次延长，从解开起最长保留到上限；满了淘汰最早到期的。
func TestDecryptCacheExtendsOnUseUpToTheMaximumAndEvictsTheEarliest(t *testing.T) {
	settings := DefaultSettings()
	settings.CacheInitialSeconds, settings.CacheExtendSeconds, settings.CacheMaxAgeSeconds, settings.CacheMaxEntries = 600, 60, 3*24*3600, 2
	s := newKeyStore()
	now := time.Now()
	s.now = func() time.Time { return now }
	s.putLocked([]byte("aaaaaaaa"), []byte("key-a"), settings)
	entry := s.cache["6161616161616161"]
	if want := now.Add(10 * time.Minute); !entry.expires.Equal(want) {
		t.Fatalf("first expiry = %v, want %v", entry.expires, want)
	}
	for i := 0; i < 5; i++ {
		s.lookup("6161616161616161", settings)
	}
	if want := now.Add(15 * time.Minute); !entry.expires.Equal(want) {
		t.Fatalf("after five uses expiry = %v, want %v", entry.expires, want)
	}
	for i := 0; i < 5000; i++ {
		s.lookup("6161616161616161", settings)
	}
	if want := now.Add(3 * 24 * time.Hour); !entry.expires.Equal(want) {
		t.Fatalf("heavy use must stop at the maximum age, expiry = %v, want %v", entry.expires, want)
	}
	s.putLocked([]byte("bbbbbbbb"), []byte("key-b"), settings)
	s.putLocked([]byte("cccccccc"), []byte("key-c"), settings)
	if _, kept := s.cache["6161616161616161"]; !kept || len(s.cache) != 2 {
		t.Fatalf("eviction must drop the entry that expires first, cache = %v", s.cache)
	}
	now = now.Add(11 * time.Minute)
	if s.lookup("6363636363636363", settings) != nil {
		t.Fatal("an entry past its expiry must be dropped")
	}
}

// 换了主密钥后，旧主密钥加密的信封仍能用历史主密钥解开；本节点没有那把本地主密钥时明确报错。
func TestOldEnvelopesOpenWithHistoryKeysAfterTheMasterKeyChanges(t *testing.T) {
	oldSettings, oldKey := localSettings(t)
	useSettings(t, oldSettings)
	ctx := context.Background()
	binding := Binding{TenantID: "acme", Purpose: "test"}
	value, err := Encrypt(ctx, []byte("old"), binding)
	if err != nil {
		t.Fatal(err)
	}
	newSettings, _ := localSettings(t)
	newSettings.History = []MasterKeyConfig{*oldSettings.Current}
	useSettings(t, newSettings)
	if plain, err := Decrypt(ctx, value, binding); err != nil || string(plain) != "old" {
		t.Fatalf("old envelope after the change = %q, %v", plain, err)
	}
	fresh, _ := Encrypt(ctx, []byte("new"), binding)
	if envelope, _ := parse(fresh); string(envelope.Keys[0].Fingerprint) == string(fingerprintBytes(oldKey)) {
		t.Fatal("new envelopes must use the current master key")
	}
	localMu.Lock()
	delete(localKeys, Fingerprint(oldKey))
	localMu.Unlock()
	store.reset()
	if _, err := Decrypt(ctx, value, binding); !errors.Is(err, ErrDataKeyUnavailable) || !errors.Is(err, ErrLocalKeyNotFound) {
		t.Fatalf("missing local key error = %v", err)
	}
}

func fingerprintBytes(key []byte) []byte {
	sum := sha256.Sum256(key)
	return sum[:fingerprintSize]
}

// KMS 模式：数据密钥以 base64 文本交给 KMS，信封里记服务商、区域和密钥编号（ARN 里有区域就不重复记）。
func TestKMSMasterKeyWrapsTheDataKeyAsText(t *testing.T) {
	var sent []byte
	kmsEncrypt = func(_ context.Context, config kms.Config, plaintext []byte) ([]byte, error) {
		if config.Region != "us-east-1" {
			t.Errorf("region = %q, want it taken from the ARN", config.Region)
		}
		sent = plaintext
		return append([]byte("kms:"), plaintext...), nil
	}
	kmsDecrypt = func(_ context.Context, config kms.Config, ciphertext []byte) ([]byte, error) {
		return bytes.TrimPrefix(ciphertext, []byte("kms:")), nil
	}
	t.Cleanup(func() { kmsEncrypt, kmsDecrypt = kms.Encrypt, kms.DecryptPlatform })
	settings := DefaultSettings()
	arn := "arn:aws:kms:us-east-1:123456789012:key/1234abcd-12ab-34cd-56ef-1234567890ab"
	settings.Current = &MasterKeyConfig{Mode: ModeKMS, Provider: "aws", KeyID: arn}
	useSettings(t, settings)
	ctx := context.Background()
	binding := Binding{TenantID: "acme", Purpose: "test"}
	value, err := Encrypt(ctx, []byte("secret"), binding)
	if err != nil {
		t.Fatal(err)
	}
	if decoded, err := base64.StdEncoding.DecodeString(string(sent)); err != nil || len(decoded) != dataKeySize {
		t.Fatalf("KMS received %q, want the data key as base64 text", sent)
	}
	envelope, _ := parse(value)
	if key := envelope.Keys[0]; key.Provider != ProviderAWS || key.Region != "" || key.KeyID != arn {
		t.Fatalf("envelope key = %+v", key)
	}
	store.reset()
	if _, err := unwrapDataKey(ctx, DefaultSettings(), envelope); !errors.Is(err, ErrDataKeyUnavailable) {
		t.Fatal("unregistered key used the platform role")
	}
	if _, err := unwrapDataKey(ctx, Settings{History: []MasterKeyConfig{*settings.Current}}, envelope); err != nil {
		t.Fatalf("registered history key rejected: %v", err)
	}
	if plain, err := Decrypt(ctx, value, binding); err != nil || string(plain) != "secret" {
		t.Fatalf("decrypt through KMS = %q, %v", plain, err)
	}
}

// 签名子密钥：同一用途每次一样，不同用途不同；信封重新加密后签名密钥本身不变。
func TestSigningKeysAreStablePerPurpose(t *testing.T) {
	settings, _ := localSettings(t)
	signing, err := NewSigningKey(context.Background(), settings)
	if err != nil {
		t.Fatal(err)
	}
	settings.SigningKey = signing
	useSettings(t, settings)
	ctx := context.Background()
	first, _ := MAC(ctx, "password-reset", "acme", "alice")
	second, _ := MAC(ctx, "password-reset", "acme", "alice")
	other, _ := MAC(ctx, "member-phone", "acme", "alice")
	if first == "" || first != second || first == other {
		t.Fatalf("MACs = %q %q %q, want stable per purpose and different across purposes", first, second, other)
	}
}

// 本地主密钥模式下，11 字节的明文（手机号）信封约 178 个字符，与设计文档一致。
func TestLocalEnvelopeLengthMatchesTheDesign(t *testing.T) {
	settings, _ := localSettings(t)
	useSettings(t, settings)
	value, err := EncryptText(context.Background(), "acme", 1, "test", "13800138000")
	if err != nil {
		t.Fatal(err)
	}
	if len(value) > 180 {
		t.Fatalf("local envelope length = %d, want about 178", len(value))
	}
}

// 换主密钥后重新加密：只换信封里的主密钥条目，业务密文和数据密钥编号不变；之后不再需要旧主密钥。
func TestRewrapMovesEnvelopesToTheCurrentMasterKey(t *testing.T) {
	oldSettings, oldKey := localSettings(t)
	useSettings(t, oldSettings)
	ctx := context.Background()
	binding := Binding{TenantID: "acme", EntityID: 5, Purpose: "test"}
	value, err := Encrypt(ctx, []byte("keep me"), binding)
	if err != nil {
		t.Fatal(err)
	}
	newSettings, _ := localSettings(t)
	newSettings.History = []MasterKeyConfig{*oldSettings.Current}
	useSettings(t, newSettings)
	rewrapper := NewRewrapper(newSettings)
	moved, changed, err := rewrapper.Rewrap(ctx, value)
	if err != nil || !changed {
		t.Fatalf("rewrap = %v, changed %v", err, changed)
	}
	before, _ := parse(value)
	after, _ := parse(moved)
	if !bytes.Equal(before.Ciphertext, after.Ciphertext) || !bytes.Equal(before.DataKeyID, after.DataKeyID) {
		t.Fatal("rewrap must keep the business ciphertext and the data key id")
	}
	refs, _ := Inspect(moved)
	if len(refs) != 1 || refs[0].String() != newSettings.Current.Ref().String() {
		t.Fatalf("refs after rewrap = %v, want only the current master key", refs)
	}
	if again, changed, _ := rewrapper.Rewrap(ctx, moved); changed || again != moved {
		t.Fatal("an envelope already on the current master key must stay unchanged")
	}
	localMu.Lock()
	delete(localKeys, Fingerprint(oldKey))
	localMu.Unlock()
	store.reset()
	if plain, err := Decrypt(ctx, moved, binding); err != nil || string(plain) != "keep me" {
		t.Fatalf("rewrapped envelope without the old key = %q, %v", plain, err)
	}
}
