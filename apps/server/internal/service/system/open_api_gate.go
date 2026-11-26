package system

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
)

type managedAPIGate struct {
	Registered, GroupActive, EndpointActive bool
	Mode                                    string
	TokenActive, RoleAllowed                bool
	ExpiresAt                               *time.Time
}

func (g managedAPIGate) allows(now time.Time) bool {
	if !g.Registered || !g.GroupActive || !g.EndpointActive {
		return false
	}
	if g.Mode == "public" {
		return true
	}
	return g.Mode == "token" && g.TokenActive && g.RoleAllowed && (g.ExpiresAt == nil || now.Before(*g.ExpiresAt))
}

func managedAPIDenied() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "API 未开放或当前调用未获授权")
}

func managedAPIInvalid(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

var managedTokenPattern = regexp.MustCompile(`^vogo_api_([a-f0-9]{32})_([a-f0-9]{64})$`)
var managedPublicPattern = regexp.MustCompile(`^pub_[a-f0-9]{32}$`)

func RandomAPIKey(prefix string, size int) (string, error) {
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(bytes), nil
}

func NewManagedAPIToken() (token, key, digest string, err error) {
	key, err = RandomAPIKey("", 16)
	if err != nil {
		return
	}
	secret, err := RandomAPIKey("", 32)
	if err != nil {
		return "", "", "", err
	}
	token = "vogo_api_" + key + "_" + secret
	hash := sha256.Sum256([]byte(token))
	return token, key, hex.EncodeToString(hash[:]), nil
}

func managedAPITokenKey(token string) (string, error) {
	parts := managedTokenPattern.FindStringSubmatch(token)
	if len(parts) != 3 {
		return "", managedAPIDenied()
	}
	return parts[1], nil
}

// ManagedAPICredentialLocator 只按格式取出开放接口凭据的定位标识：publicKey 本身，或 Token 中的 Key ID（不含密钥）。
// 不查库、不校验密钥，供限流在门禁查库之前按凭据计数；格式不对时 ok 为 false。
func ManagedAPICredentialLocator(token, publicKey string) (public bool, locator string, ok bool) {
	if publicKey != "" {
		return true, publicKey, token == "" && managedPublicPattern.MatchString(publicKey)
	}
	key, err := managedAPITokenKey(token)
	return false, key, err == nil
}

func verifyManagedAPIToken(token, digest string) bool {
	if _, err := managedAPITokenKey(token); err != nil {
		return false
	}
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
