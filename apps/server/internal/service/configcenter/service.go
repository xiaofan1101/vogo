package configcenter

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"
	"github.com/lib/pq"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/runmode"
)

const encryptedValuePrefix = "aesgcm:v1:"

var (
	appCodePattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{1,63}$`)
	environmentPattern   = regexp.MustCompile(`^[A-Z][A-Z0-9_-]{1,31}$`)
	clusterPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	namespaceNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	itemKeyPattern       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,255}$`)
	serviceInstance      = &Service{}
)

type Service struct{}

func ConfigCenter() *Service {
	return serviceInstance
}

func tenantIDFromContext(ctx context.Context) string {
	return bizctx.TenantID(ctx)
}

func userIDFromContext(ctx context.Context) int64 {
	return bizctx.UserID(ctx)
}

// configCenterError 创建参数或业务校验不通过的报错；key 是翻译表里的编码（config_center.*）。
func configCenterError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

// configReleaseReviewPermission 是审批配置发布的按钮权限，关闭环境审批同样要求它。
const configReleaseReviewPermission = "config-center:release:review"

// configCenterPermissionError 创建缺少权限的报错；key 是翻译表里的编码（config_center.*）。
func configCenterPermissionError(key string) error {
	return inputerror.New(consts.CodeNoPermission, key)
}

func isUniqueViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505"
}

func normalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

// repositoryDefaultAESKey 是仓库配置文件里的开发密钥，生产环境必须覆盖。
const repositoryDefaultAESKey = "12345678901234567890123456789012"

func configCenterEncryptionKey(ctx context.Context) ([]byte, error) {
	return configCenterKeyForMode(gmode.Mode(), g.Cfg().MustGet(ctx, "configCenter.configAesKey", "").String())
}

func configCenterKeyForMode(mode, key string) ([]byte, error) {
	key = strings.TrimSpace(key)
	switch len(key) {
	case 16, 24, 32:
	default:
		return nil, configCenterError("config_center.aes_key_length_invalid")
	}
	if runmode.IsProduct(mode) && key == repositoryDefaultAESKey {
		return nil, configCenterError("config_center.aes_key_default_in_production")
	}
	return []byte(key), nil
}

// configCenterValueAAD 把密文绑定到租户和配置键：复制到其他租户或其他配置键的密文无法解密。
// 同步、回滚等在同一租户内按相同配置键复制密文的流程不受影响；把密文带到其他环境或其他应用另需“下发加密配置”权限，见 secret_scope.go。
func configCenterValueAAD(tenantID, itemKey string) []byte {
	return []byte("vogo:config-center:item:v1\x00" + tenantID + "\x00" + itemKey)
}

func encryptConfigCenterValue(ctx context.Context, tenantID, itemKey, plain string) (string, error) {
	key, err := configCenterEncryptionKey(ctx)
	if err != nil {
		return "", err
	}
	return sealConfigCenterValue(key, tenantID, itemKey, plain)
}

func decryptConfigCenterValue(ctx context.Context, tenantID, itemKey, encrypted string) (string, error) {
	key, err := configCenterEncryptionKey(ctx)
	if err != nil {
		return "", err
	}
	return openConfigCenterValue(key, tenantID, itemKey, encrypted)
}

func sealConfigCenterValue(key []byte, tenantID, itemKey, plain string) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nil, nonce, []byte(plain), configCenterValueAAD(tenantID, itemKey))
	payload := append(nonce, sealed...)
	return encryptedValuePrefix + base64.RawStdEncoding.EncodeToString(payload), nil
}

func openConfigCenterValue(key []byte, tenantID, itemKey, encrypted string) (string, error) {
	if !strings.HasPrefix(encrypted, encryptedValuePrefix) {
		return "", configCenterError("config_center.ciphertext_invalid")
	}
	payload, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encrypted, encryptedValuePrefix))
	if err != nil {
		return "", configCenterError("config_center.ciphertext_invalid")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(payload) <= aead.NonceSize() {
		return "", configCenterError("config_center.ciphertext_invalid")
	}
	plain, err := aead.Open(nil, payload[:aead.NonceSize()], payload[aead.NonceSize():], configCenterValueAAD(tenantID, itemKey))
	if err != nil {
		return "", fmt.Errorf("解密配置值失败: %w", err)
	}
	return string(plain), nil
}
