package envelope

import (
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"

	"vogo/internal/consts"
)

// SigningKeyPurpose 是签名密钥信封绑定的用途。
const SigningKeyPurpose = "system.signing_key"

var (
	signingMu       sync.Mutex
	signingEnvelope string
	signingRoot     []byte
)

// NewSigningKey 生成一把签名密钥并用给定配置的主密钥加密，返回信封（首次配置主密钥时调用）。
func NewSigningKey(ctx context.Context, settings Settings) (string, error) {
	root := make([]byte, dataKeySize)
	if _, err := rand.Read(root); err != nil {
		return "", err
	}
	return EncryptWith(ctx, settings, root, signingBinding())
}

func signingBinding() Binding {
	return Binding{TenantID: consts.DefaultTenantId, Purpose: SigningKeyPurpose}
}

// SigningKey 返回某个用途的签名子密钥（HKDF-SHA256 从签名密钥派生）。用于必须「同样输入得到同样结果」的场景：
// 验证码校验值、手机号哈希、OAuth 校验值等。没有配置主密钥时返回 ErrMasterKeyMissing。
func SigningKey(ctx context.Context, purpose string) ([]byte, error) {
	settings, err := currentSettings(ctx)
	if err != nil {
		return nil, err
	}
	if settings.Current == nil || settings.SigningKey == "" {
		warnMissing(ctx, purpose)
		return nil, ErrMasterKeyMissing
	}
	root, err := signingRootKey(ctx, settings)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha256.New, root, nil, "vogo:signing:"+purpose, dataKeySize)
}

// MAC 用某个用途的签名子密钥对若干字段算 HMAC-SHA256，返回十六进制；字段之间用 0 字节分隔。
func MAC(ctx context.Context, purpose string, fields ...string) (string, error) {
	key, err := SigningKey(ctx, purpose)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(strings.Join(fields, "\x00")))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// signingRootKey 解开签名密钥并常驻内存；信封换了（换主密钥后重新加密）才重新解。
func signingRootKey(ctx context.Context, settings Settings) ([]byte, error) {
	signingMu.Lock()
	if settings.SigningKey == signingEnvelope && signingRoot != nil {
		root := signingRoot
		signingMu.Unlock()
		return root, nil
	}
	signingMu.Unlock()
	root, err := DecryptWith(ctx, settings, settings.SigningKey, signingBinding())
	if err != nil {
		return nil, err
	}
	signingMu.Lock()
	signingEnvelope, signingRoot = settings.SigningKey, root
	signingMu.Unlock()
	return root, nil
}

// ResetCaches 丢掉本进程缓存的数据密钥、解密缓存和签名密钥，相当于进程重启后的状态（测试里模拟主密钥丢失后重启用）。
func ResetCaches() {
	store.reset()
	signingMu.Lock()
	signingEnvelope, signingRoot = "", nil
	signingMu.Unlock()
	Invalidate()
}
