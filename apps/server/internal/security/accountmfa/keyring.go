package accountmfa

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/runmode"
)

// 二次验证专用 AES Key 的环境变量和配置项。环境变量优先，未设置时读 manifest/config/config.yaml 的 accountMfa 段；
// 与任务中心、Agent 中心的密钥一样支持编号和旧密钥（轮换期间旧密文仍能解密，下次写入时改用主密钥）。
const (
	EnvKey          = "VOGO_ACCOUNT_MFA_AES_KEY"
	EnvKeyID        = "VOGO_ACCOUNT_MFA_AES_KEY_ID"
	EnvPreviousKeys = "VOGO_ACCOUNT_MFA_AES_PREVIOUS_KEYS"

	configKey          = "accountMfa.aesKey"
	configKeyID        = "accountMfa.aesKeyId"
	configPreviousKeys = "accountMfa.aesPreviousKeys"
	defaultKeyID       = "v1"
)

// repositoryDefaultAESKey 是仓库开发配置里的默认值，生产模式拒绝使用。
const repositoryDefaultAESKey = "12345678901234567890123456789012"

// Keyring 是当前主密钥和轮换中保留的旧密钥。
type Keyring struct {
	PrimaryID string
	Primary   []byte
	Previous  map[string][]byte
}

// ResolveKeyring 按当前运行模式读取并校验密钥。
func ResolveKeyring(ctx context.Context) (Keyring, error) {
	return resolveKeyringForMode(ctx, gmode.Mode())
}

// ValidateStartup 在启动时检查二次验证密钥：长度不对、编号无效或生产模式用了仓库默认值时拒绝启动。
func ValidateStartup(ctx context.Context, mode string) error {
	_, err := resolveKeyringForMode(ctx, mode)
	return err
}

func resolveKeyringForMode(ctx context.Context, mode string) (Keyring, error) {
	primary := strings.TrimSpace(os.Getenv(EnvKey))
	if primary == "" {
		primary = configString(ctx, configKey, "")
	}
	keyID := strings.TrimSpace(os.Getenv(EnvKeyID))
	if keyID == "" {
		keyID = configString(ctx, configKeyID, defaultKeyID)
	}
	previous, err := resolvePreviousKeys(ctx)
	if err != nil {
		return Keyring{}, err
	}
	keyring := Keyring{PrimaryID: keyID, Primary: []byte(primary), Previous: previous}
	if err = validateKeyringForMode(mode, keyring); err != nil {
		return Keyring{}, err
	}
	return keyring, nil
}

func resolvePreviousKeys(ctx context.Context) (map[string][]byte, error) {
	values := map[string]string{}
	if raw, exists := os.LookupEnv(EnvPreviousKeys); exists {
		if strings.TrimSpace(raw) != "" && json.Unmarshal([]byte(raw), &values) != nil {
			return nil, fmt.Errorf("%s 必须是 JSON 对象", EnvPreviousKeys)
		}
	} else if value, err := g.Cfg().Get(ctx, configPreviousKeys); err == nil && !value.IsEmpty() {
		values = value.MapStrStr()
	}
	result := make(map[string][]byte, len(values))
	for id, value := range values {
		result[strings.TrimSpace(id)] = []byte(strings.TrimSpace(value))
	}
	return result, nil
}

func validateKeyringForMode(mode string, keyring Keyring) error {
	if strings.TrimSpace(keyring.PrimaryID) == "" {
		return fmt.Errorf("二次验证 AES Key 编号（%s）不能为空", configKeyID)
	}
	if !validKeyLength(keyring.Primary) {
		return fmt.Errorf("二次验证 AES Key（%s）必须是 16、24 或 32 字节", EnvKey)
	}
	for id, key := range keyring.Previous {
		if strings.TrimSpace(id) == "" || id == keyring.PrimaryID {
			return fmt.Errorf("二次验证旧密钥（%s）的编号无效或与当前编号相同", EnvPreviousKeys)
		}
		if !validKeyLength(key) {
			return fmt.Errorf("二次验证旧密钥（%s）必须是 16、24 或 32 字节", EnvPreviousKeys)
		}
	}
	if runmode.IsProduct(mode) {
		if string(keyring.Primary) == repositoryDefaultAESKey {
			return fmt.Errorf("生产环境必须替换仓库默认的二次验证 AES Key（%s）", EnvKey)
		}
		for _, key := range keyring.Previous {
			if string(key) == repositoryDefaultAESKey {
				return fmt.Errorf("生产环境的二次验证旧密钥（%s）不能包含仓库默认值", EnvPreviousKeys)
			}
		}
	}
	return nil
}

// keyByID 返回编号对应的密钥：当前编号返回主密钥，否则在旧密钥中查找。
func (k Keyring) keyByID(id string) ([]byte, bool) {
	if id == k.PrimaryID {
		return k.Primary, true
	}
	key, ok := k.Previous[id]
	return key, ok
}

func validKeyLength(key []byte) bool {
	switch len(key) {
	case 16, 24, 32:
		return true
	default:
		return false
	}
}

func configString(ctx context.Context, key, fallback string) string {
	value, err := g.Cfg().Get(ctx, key, fallback)
	if err != nil {
		return fallback
	}
	return strings.TrimSpace(value.String())
}
