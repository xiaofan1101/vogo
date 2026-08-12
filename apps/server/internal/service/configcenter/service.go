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

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/lib/pq"

	"vogo/internal/consts"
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
	r := ghttp.RequestFromCtx(ctx)
	if r == nil {
		return ""
	}
	return strings.TrimSpace(r.GetCtxVar(consts.CtxKeyTenantId).String())
}

func userIDFromContext(ctx context.Context) int64 {
	r := ghttp.RequestFromCtx(ctx)
	if r == nil {
		return 0
	}
	return r.GetCtxVar(consts.CtxKeyUserId).Int64()
}

func configCenterError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func configCenterPermissionError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), message)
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

func configCenterEncryptionKey(ctx context.Context) ([]byte, error) {
	key := strings.TrimSpace(g.Cfg().MustGet(ctx, "configCenter.configAesKey", "").String())
	switch len(key) {
	case 16, 24, 32:
		return []byte(key), nil
	default:
		return nil, configCenterError("配置中心 AES Key 必须配置为 16、24 或 32 字节")
	}
}

func encryptConfigCenterValue(ctx context.Context, plain string) (string, error) {
	key, err := configCenterEncryptionKey(ctx)
	if err != nil {
		return "", err
	}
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
	sealed := aead.Seal(nil, nonce, []byte(plain), nil)
	payload := append(nonce, sealed...)
	return encryptedValuePrefix + base64.RawStdEncoding.EncodeToString(payload), nil
}

func decryptConfigCenterValue(ctx context.Context, encrypted string) (string, error) {
	if !strings.HasPrefix(encrypted, encryptedValuePrefix) {
		return "", configCenterError("密文配置格式无效")
	}
	key, err := configCenterEncryptionKey(ctx)
	if err != nil {
		return "", err
	}
	payload, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encrypted, encryptedValuePrefix))
	if err != nil {
		return "", configCenterError("密文配置格式无效")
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
		return "", configCenterError("密文配置格式无效")
	}
	plain, err := aead.Open(nil, payload[:aead.NonceSize()], payload[aead.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("解密配置值失败: %w", err)
	}
	return string(plain), nil
}
