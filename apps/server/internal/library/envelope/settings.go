package envelope

import (
	"context"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
	"time"

	"vogo/internal/library/kms"
)

// 主密钥来源：外部 KMS 或本地主密钥文件。
const (
	ModeKMS   = "kms"
	ModeLocal = "local"
)

// MasterKeyConfig 是后台「Server中心 → 加密主密钥」里的一把主密钥。KMS 的访问凭据不在这里，走云厂商角色等默认凭据链。
type MasterKeyConfig struct {
	Mode     string `json:"mode"`
	Provider string `json:"provider,omitempty"`
	// Region 是 KMS 区域；Azure 是 Key Vault 地址；AWS 密钥编号是 ARN 时可留空。
	Region string `json:"region,omitempty"`
	// KeyID 是 KMS 密钥编号；Azure 是密钥名称。
	KeyID string `json:"keyId,omitempty"`
	// KeyVersion 只用于 Azure：加密要固定在一个密钥版本上，解密要用同一个版本。
	KeyVersion string `json:"keyVersion,omitempty"`
	// Endpoint 是可选的专属或内网 KMS 地址。
	Endpoint string `json:"endpoint,omitempty"`
	// Fingerprint 是本地主密钥的指纹（SHA-256 前 8 字节的十六进制）。
	Fingerprint string `json:"fingerprint,omitempty"`
	AddedAt     string `json:"addedAt,omitempty"`
	// RetiredAt 是这把主密钥被换下、进入历史主密钥的时间。
	RetiredAt string `json:"retiredAt,omitempty"`
}

// Settings 是加密功能的全部配置，存在平台的系统配置里。
type Settings struct {
	Current *MasterKeyConfig  `json:"current,omitempty"`
	History []MasterKeyConfig `json:"history,omitempty"`
	// ReuseSeconds、MaxUses：本进程的数据密钥用满时长或加密次数（先到者）就换新。
	ReuseSeconds int64 `json:"reuseSeconds"`
	MaxUses      int64 `json:"maxUses"`
	// 解密缓存：首次解开后 CacheInitialSeconds 过期，每用一次延长 CacheExtendSeconds，
	// 从解开起最长 CacheMaxAgeSeconds，最多 CacheMaxEntries 把。
	CacheInitialSeconds int64 `json:"cacheInitialSeconds"`
	CacheExtendSeconds  int64 `json:"cacheExtendSeconds"`
	CacheMaxAgeSeconds  int64 `json:"cacheMaxAgeSeconds"`
	CacheMaxEntries     int   `json:"cacheMaxEntries"`
	// SigningKey 是用信封加密后的签名密钥。
	SigningKey string `json:"signingKey,omitempty"`
}

// 默认值见设计文档「数据密钥复用与解密缓存」。
const (
	DefaultReuseSeconds        = 24 * 60 * 60
	DefaultMaxUses             = 100_000_000
	DefaultCacheInitialSeconds = 10 * 60
	DefaultCacheExtendSeconds  = 60
	DefaultCacheMaxAgeSeconds  = 3 * 24 * 60 * 60
	DefaultCacheMaxEntries     = 10_000
)

// DefaultSettings 返回没有主密钥、各数值取默认的配置。
func DefaultSettings() Settings {
	return Settings{
		ReuseSeconds: DefaultReuseSeconds, MaxUses: DefaultMaxUses,
		CacheInitialSeconds: DefaultCacheInitialSeconds, CacheExtendSeconds: DefaultCacheExtendSeconds,
		CacheMaxAgeSeconds: DefaultCacheMaxAgeSeconds, CacheMaxEntries: DefaultCacheMaxEntries,
	}
}

// withDefaults 把没填或不合法的数值换成默认值。
func (s Settings) withDefaults() Settings {
	d := DefaultSettings()
	if s.ReuseSeconds <= 0 {
		s.ReuseSeconds = d.ReuseSeconds
	}
	if s.MaxUses <= 0 {
		s.MaxUses = d.MaxUses
	}
	if s.CacheInitialSeconds <= 0 {
		s.CacheInitialSeconds = d.CacheInitialSeconds
	}
	if s.CacheExtendSeconds < 0 {
		s.CacheExtendSeconds = d.CacheExtendSeconds
	}
	if s.CacheMaxAgeSeconds <= 0 {
		s.CacheMaxAgeSeconds = d.CacheMaxAgeSeconds
	}
	if s.CacheMaxEntries <= 0 {
		s.CacheMaxEntries = d.CacheMaxEntries
	}
	return s
}

// ref 是主密钥在信封里的标识：本地按指纹，KMS 按服务商、区域和密钥编号。
func (c MasterKeyConfig) ref() string {
	if c.Mode == ModeLocal {
		return "local:" + strings.ToLower(c.Fingerprint)
	}
	key := c.envelopeKey()
	return c.Provider + ":" + key.Region + ":" + key.KeyID
}

// envelopeKey 返回写进信封的主密钥说明（不含加密后的数据密钥）。
func (c MasterKeyConfig) envelopeKey() wrappedKey {
	if c.Mode == ModeLocal {
		fingerprint, _ := hex.DecodeString(c.Fingerprint)
		return wrappedKey{Fingerprint: fingerprint}
	}
	provider, _ := ProviderByName(c.Provider)
	key := wrappedKey{Provider: provider, Region: c.Region, KeyID: c.KeyID}
	switch provider {
	case ProviderAWS:
		if kms.AWSRegionFromARN(c.KeyID) != "" {
			key.Region = ""
		}
	case ProviderGCP:
		key.Region = ""
	case ProviderAzure:
		key.KeyID = c.KeyID + "/" + c.KeyVersion
	}
	return key
}

// kmsConfig 把主密钥配置转成 KMS 调用参数。
func (c MasterKeyConfig) kmsConfig() kms.Config {
	config := kms.Config{Provider: c.Provider, KeyID: c.KeyID, Region: c.Region, Endpoint: c.Endpoint}
	switch c.Provider {
	case "aws":
		if region := kms.AWSRegionFromARN(c.KeyID); region != "" && config.Region == "" {
			config.Region = region
		}
	case "azure":
		config.VaultURL, config.Region, config.KeyVersion = c.Region, "", c.KeyVersion
	}
	return config
}

// kmsConfigFromEnvelope 按信封里的说明组出 KMS 调用参数（用默认凭据链）；配置里登记过同一把密钥时带上它的专属地址。
func kmsConfigFromEnvelope(key wrappedKey, known []MasterKeyConfig) kms.Config {
	for _, config := range known {
		if config.Mode == ModeKMS && sameKey(config.envelopeKey(), key) {
			return config.kmsConfig()
		}
	}
	config := kms.Config{Provider: key.Provider.Name(), KeyID: key.KeyID, Region: key.Region}
	switch key.Provider {
	case ProviderAWS:
		if config.Region == "" {
			config.Region = kms.AWSRegionFromARN(key.KeyID)
		}
	case ProviderAzure:
		name, version, _ := strings.Cut(key.KeyID, "/")
		config.VaultURL, config.Region, config.KeyID, config.KeyVersion = key.Region, "", name, version
	}
	return config
}

func sameKey(a, b wrappedKey) bool {
	return a.Provider == b.Provider && a.Region == b.Region && a.KeyID == b.KeyID && string(a.Fingerprint) == string(b.Fingerprint)
}

// settingsRefresh 是各节点重新读取配置的间隔；本节点保存后立即生效（Invalidate）。
const settingsRefresh = 5 * time.Second

var (
	settingsMu     sync.Mutex
	settingsLoader func(context.Context) (Settings, error)
	settingsCached *Settings
	settingsAt     time.Time
)

// SetLoader 设置读取加密配置的函数（由后台「Server中心 → 加密主密钥」的服务在启动时注册）。
func SetLoader(loader func(context.Context) (Settings, error)) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	settingsLoader, settingsCached = loader, nil
}

// Invalidate 让下一次加解密重新读取配置。
func Invalidate() {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	settingsCached = nil
}

// currentSettings 读取配置并缓存几秒。测试里没有注册读取函数时，用一把临时的本地主密钥。
func currentSettings(ctx context.Context) (Settings, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if settingsCached != nil && time.Since(settingsAt) < settingsRefresh {
		return *settingsCached, nil
	}
	if settingsLoader == nil {
		if testing.Testing() {
			return testFallbackSettings(), nil
		}
		return DefaultSettings(), nil
	}
	settings, err := settingsLoader(ctx)
	if err != nil {
		return Settings{}, err
	}
	settings = settings.withDefaults()
	settingsCached, settingsAt = &settings, time.Now()
	return settings, nil
}
