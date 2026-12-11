package openapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"vogo/internal/consts"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/token"
	"vogo/internal/model"
)

type managedAPIGate struct {
	Registered, EndpointActive bool
	Mode                       string
	TokenActive, RoleAllowed   bool
	ExpiresAt                  *time.Time
}

func (g managedAPIGate) allows(now time.Time) bool {
	if !g.Registered || !g.EndpointActive {
		return false
	}
	if g.Mode == "public" {
		return true
	}
	return g.Mode == "token" && g.TokenActive && g.RoleAllowed && (g.ExpiresAt == nil || now.Before(*g.ExpiresAt))
}

func managedAPIDenied() error {
	return inputerror.New(consts.CodeNoPermission, "openapi.not_open")
}

// managedAPIInvalid 创建开放 API 管理的参数报错；key 是翻译表里的编码。
func managedAPIInvalid(key string) error {
	return inputerror.Invalid(key)
}

// 开放接口凭据带服务端签名：Token 为 vogo_api_<Key ID>_<密钥>_<签名>，publicKey 为 pub_<随机标识>_<签名>，
// 签名是开放接口凭据签名密钥（系统签名密钥按用途派生的子密钥，见 token.OpenAPICredentialSecret）对凭据其余部分的
// HMAC-SHA256（取前 managedCredentialTagBytes 字节）。
// 限流和门禁先在进程内验签：伪造或改动过的凭据（包括知道别人的 Key ID 后改动密钥部分）不查凭据表直接拒绝，
// 限流也不把它计到任何凭据名下，所以不需要按来源 IP 统计鉴权失败、连带拦截同一出口的调用方。
// 签名只防伪造，不代替密钥：Token 的密钥仍按摘要查库比对，只拿到签名密钥也调用不了任何接口。
// 没有配置加密主密钥时签发失败并提示去配置（envelope.ErrMasterKeyMissing），验签一律按未获授权拒绝。
var managedTokenPattern = regexp.MustCompile(`^vogo_api_([a-f0-9]{32})_([a-f0-9]{64})_([a-f0-9]{24})$`)
var managedPublicPattern = regexp.MustCompile(`^pub_([a-f0-9]{32})_([a-f0-9]{24})$`)

const (
	// managedCredentialTagBytes 是签名截取的字节数（96 位），在线猜中签名的概率可以忽略；publicKey 连同签名不超过 64 个字符。
	managedCredentialTagBytes = 12
	managedTokenSignDomain    = "vogo/open-api-credential/token/v1"
	managedPublicSignDomain   = "vogo/open-api-credential/public/v1"
)

func randomHex(size int) (string, error) {
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func managedCredentialTag(secret []byte, domain string, parts ...string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(domain))
	for _, part := range parts {
		_, _ = mac.Write([]byte{0})
		_, _ = mac.Write([]byte(part))
	}
	return hex.EncodeToString(mac.Sum(nil)[:managedCredentialTagBytes])
}

// NewManagedAPIToken 生成带签名的 Token，返回明文、Key ID 和完整 Token 的 SHA-256 摘要（入库只存摘要）。
// 没有配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
func NewManagedAPIToken(ctx context.Context) (apiToken, key, digest string, err error) {
	signing, err := token.OpenAPICredentialSecret(ctx)
	if err != nil {
		return "", "", "", err
	}
	if key, err = randomHex(16); err != nil {
		return "", "", "", err
	}
	secret, err := randomHex(32)
	if err != nil {
		return "", "", "", err
	}
	apiToken = "vogo_api_" + key + "_" + secret + "_" + managedCredentialTag(signing, managedTokenSignDomain, key, secret)
	hash := sha256.Sum256([]byte(apiToken))
	return apiToken, key, hex.EncodeToString(hash[:]), nil
}

// NewManagedAPIPublicKey 生成带签名的 publicKey。没有配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
func NewManagedAPIPublicKey(ctx context.Context) (string, error) {
	signing, err := token.OpenAPICredentialSecret(ctx)
	if err != nil {
		return "", err
	}
	id, err := randomHex(16)
	if err != nil {
		return "", err
	}
	return "pub_" + id + "_" + managedCredentialTag(signing, managedPublicSignDomain, id), nil
}

// managedAPICredential 校验凭据的格式和签名，返回凭据类型和定位标识（publicKey 本身，或 Token 的 Key ID）。
// 只在进程内计算、不查凭据表；格式或签名不对时返回“未获授权”。没有配置加密主密钥时签不出凭据，也就没有能验过的凭据，
// 同样返回“未获授权”，不把“去配置主密钥”的提示交给外部调用方；签名密钥读取失败（如 KMS 不可达）时返回该错误。
func managedAPICredential(ctx context.Context, apiToken, publicKey string) (public bool, locator string, err error) {
	signing, err := token.OpenAPICredentialSecret(ctx)
	if errors.Is(err, envelope.ErrMasterKeyMissing) {
		return false, "", managedAPIDenied()
	}
	if err != nil {
		return false, "", err
	}
	if publicKey != "" {
		parts := managedPublicPattern.FindStringSubmatch(publicKey)
		if apiToken != "" || len(parts) != 3 || !hmac.Equal([]byte(parts[2]), []byte(managedCredentialTag(signing, managedPublicSignDomain, parts[1]))) {
			return true, "", managedAPIDenied()
		}
		return true, publicKey, nil
	}
	parts := managedTokenPattern.FindStringSubmatch(apiToken)
	if len(parts) != 4 || !hmac.Equal([]byte(parts[3]), []byte(managedCredentialTag(signing, managedTokenSignDomain, parts[1], parts[2]))) {
		return false, "", managedAPIDenied()
	}
	return false, parts[1], nil
}

// ManagedAPICredentialLocator 校验凭据签名后取出定位标识：publicKey 本身，或 Token 中的 Key ID（不含密钥）。
// 不查凭据表，供限流在门禁查库之前按凭据计数；格式或签名不对（伪造、改动过的凭据）、没有配置加密主密钥或读不到签名密钥时
// ok 为 false，只按 IP 计数。
func ManagedAPICredentialLocator(ctx context.Context, token, publicKey string) (public bool, locator string, ok bool) {
	public, locator, err := managedAPICredential(ctx, token, publicKey)
	return public, locator, err == nil
}

// verifyManagedAPIToken 比对完整 Token 的摘要；调用前已由 managedAPICredential 校验格式和签名。
func verifyManagedAPIToken(token, digest string) bool {
	hash := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(hash[:])), []byte(digest)) == 1
}

// OpenAPICodeForRoute matches the server's route template, never a supplied URL.
func OpenAPICodeForRoute(method, path string) string {
	for _, item := range openAPICatalog {
		if item.Method == strings.ToUpper(method) && item.Path == path {
			return item.Code
		}
	}
	return ""
}

type openAPIAccessContextKey struct{}

func WithOpenAPIAccess(ctx context.Context, identity model.OpenAPIAccess) context.Context {
	return context.WithValue(ctx, openAPIAccessContextKey{}, identity)
}

func CurrentOpenAPIAccess(ctx context.Context) (model.OpenAPIAccess, error) {
	value, ok := ctx.Value(openAPIAccessContextKey{}).(model.OpenAPIAccess)
	if !ok || value.TenantId == "" || value.RegistrationId <= 0 {
		return value, managedAPIDenied()
	}
	return value, nil
}

// OpenAPICodeForURL recognizes only compiled methods and path segments. It is
// used before router dispatch so a newly bound /api handler is closed by default.
func OpenAPICodeForURL(method, path string) string {
	actual := strings.Split(path, "/")
	for _, api := range openAPICatalog {
		if api.Method != method {
			continue
		}
		pattern := strings.Split(api.Path, "/")
		if len(pattern) != len(actual) {
			continue
		}
		match := true
		for i, part := range pattern {
			if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
				if actual[i] == "" {
					match = false
					break
				}
			} else if part != actual[i] {
				match = false
				break
			}
		}
		if match {
			return api.Code
		}
	}
	return ""
}
