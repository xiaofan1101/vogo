// Package token 签发和解析后台、会员的访问令牌（JWT），启动时校验 JWT 签名密钥，并提供附件下载签名密钥
// 和开放接口凭据签名密钥。
package token

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/golang-jwt/jwt/v5"

	"vogo/utility/runmode"
)

const (
	jwtIssuer                    = "vogo"
	jwtTokenTypeAccess           = "access"
	jwtTokenTypeMemberAccess     = "member_access"
	defaultAccessExpireSeconds   = 7200
	minimumProductJWTSecretBytes = 32

	repositoryDefaultJWTAccessSecret       = "vogo-access-secret-key-change-in-production"
	repositoryDefaultJWTMemberAccessSecret = "vogo-member-access-secret-key-change-in-production"
	attachmentDownloadSigningKeyDomain     = "vogo/jwt-access-derived-key/attachment-download/v1"
	serverClusterSyncKeyDomain             = "vogo/jwt-access-derived-key/server-cluster-sync/v1"
)

// startupSecrets 是启动时校验的签名密钥：两个 JWT 密钥（后台、会员）。
type startupSecrets struct {
	access       string
	memberAccess string
}

// JwtClaims JWT 载荷
type JwtClaims struct {
	UserId         int64   `json:"userId"`
	TenantId       string  `json:"tenantId"`
	Username       string  `json:"username"`
	RoleIds        []int64 `json:"roleIds"`
	SessionId      string  `json:"sessionId"`
	SessionVersion int64   `json:"sessionVersion"`
	// 绑定登录时的手动改密要求，旧会话不受后续设置影响。
	PasswordChangeRequestID int64  `json:"passwordChangeRequestId,omitempty"`
	TokenType               string `json:"tokenType"`
	jwt.RegisteredClaims
}

// MemberJwtClaims 前台会员 JWT 载荷。
type MemberJwtClaims struct {
	MemberId       int64  `json:"memberId"`
	TenantId       string `json:"tenantId"`
	Username       string `json:"username"`
	SessionId      string `json:"sessionId"`
	SessionVersion int64  `json:"sessionVersion"`
	Purpose        string `json:"purpose"`
	TokenType      string `json:"tokenType"`
	jwt.RegisteredClaims
}

// ValidateSigningSecrets 在启动时校验 JWT 签名密钥（后台、会员）：不能为空；
// 生产模式下不能是仓库默认值、不能短于 32 字节、两者不能相同。
func ValidateSigningSecrets(ctx context.Context, mode string) error {
	secrets, err := loadStartupSecrets(ctx)
	if err != nil {
		return err
	}
	return validateStartupSecretsForMode(mode, secrets)
}

func loadStartupSecrets(ctx context.Context) (startupSecrets, error) {
	access, err := jwtConfigString(ctx, "jwt.accessSecret")
	if err != nil {
		return startupSecrets{}, err
	}
	memberAccess, err := jwtConfigString(ctx, "jwt.memberAccessSecret")
	if err != nil {
		return startupSecrets{}, err
	}
	return startupSecrets{access: access, memberAccess: memberAccess}, nil
}

func jwtConfigString(ctx context.Context, key string) (string, error) {
	value, err := g.Cfg().Get(ctx, key, "")
	if err != nil {
		return "", gerror.Wrapf(err, "读取 %s 失败", key)
	}
	return value.String(), nil
}

func validateStartupSecretsForMode(mode string, secrets startupSecrets) error {
	configured := []struct {
		key          string
		value        string
		defaultValue string
	}{
		{key: "jwt.accessSecret", value: secrets.access, defaultValue: repositoryDefaultJWTAccessSecret},
		{key: "jwt.memberAccessSecret", value: secrets.memberAccess, defaultValue: repositoryDefaultJWTMemberAccessSecret},
	}
	for _, item := range configured {
		if strings.TrimSpace(item.value) == "" {
			return gerror.Newf("%s 不能为空", item.key)
		}
	}
	if !runmode.IsProduct(mode) {
		return nil
	}
	for _, item := range configured {
		if strings.TrimSpace(item.value) == item.defaultValue {
			return gerror.Newf("生产模式必须覆盖仓库默认的 %s", item.key)
		}
		if len([]byte(strings.TrimSpace(item.value))) < minimumProductJWTSecretBytes {
			return gerror.Newf("生产模式的 %s 长度不能少于 %d 字节", item.key, minimumProductJWTSecretBytes)
		}
	}
	for i := range configured {
		for j := i + 1; j < len(configured); j++ {
			if strings.TrimSpace(configured[i].value) == strings.TrimSpace(configured[j].value) {
				return gerror.Newf("生产模式的 %s 与 %s 必须使用不同密钥", configured[i].key, configured[j].key)
			}
		}
	}
	return nil
}

func jwtSigningSecret(ctx context.Context, key string) ([]byte, error) {
	secret, err := jwtConfigString(ctx, key)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(secret) == "" {
		return nil, gerror.Newf("%s 不能为空", key)
	}
	return []byte(secret), nil
}

// AttachmentDownloadSigningKey derives a purpose-specific key from the JWT
// access secret. The explicit domain prevents attachment tokens from being
// accepted as JWTs or by another HMAC-based feature that shares the master key.
func AttachmentDownloadSigningKey(ctx context.Context) ([]byte, error) {
	masterKey, err := jwtSigningSecret(ctx, "jwt.accessSecret")
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, masterKey)
	_, _ = mac.Write([]byte(attachmentDownloadSigningKeyDomain))
	return mac.Sum(nil), nil
}

// ServerClusterSyncKey 是 Server 节点之间同步本地主密钥用的签名密钥：从 JWT access secret 按专用用途派生。
// 每台 Server 节点的配置文件里都有这把 secret（多节点必须一致，否则登录令牌在节点间也不通用），数据库和 Redis 里没有，
// 只改得了数据库或 Redis 的人伪造不了节点公钥签名和同步消息。
func ServerClusterSyncKey(ctx context.Context) ([]byte, error) {
	masterKey, err := jwtSigningSecret(ctx, "jwt.accessSecret")
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, masterKey)
	_, _ = mac.Write([]byte(serverClusterSyncKeyDomain))
	return mac.Sum(nil), nil
}

func parseJWT(tokenString string, claims jwt.Claims, secret []byte) (*jwt.Token, error) {
	return jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, gerror.New("不允许的 JWT 签名算法")
		}
		return secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
}

// GenerateAccessTokenWithSessionVersionAndExpireSeconds 生成绑定数据库会话版本的 AccessToken。
func GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx context.Context, userId int64, tenantId, username string, roleIds []int64, sessionId string, sessionVersion, passwordChangeRequestID int64, expireSeconds int) (string, error) {
	secret, err := jwtSigningSecret(ctx, "jwt.accessSecret")
	if err != nil {
		return "", err
	}
	if sessionVersion <= 0 {
		return "", gerror.New("会话版本无效")
	}
	if expireSeconds <= 0 {
		expireSeconds = defaultAccessExpireSeconds
	}
	claims := JwtClaims{
		UserId:                  userId,
		TenantId:                tenantId,
		Username:                username,
		RoleIds:                 roleIds,
		SessionId:               sessionId,
		PasswordChangeRequestID: passwordChangeRequestID,
		SessionVersion:          sessionVersion,
		TokenType:               jwtTokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expireSeconds) * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    jwtIssuer,
			ID:        sessionId,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// GenerateMemberAccessTokenWithSessionVersion 生成绑定数据库会话版本的前台会员 AccessToken。
// expireSeconds 是令牌和服务端会话共用的有效期，由调用方按租户的系统参数传入。
func GenerateMemberAccessTokenWithSessionVersion(ctx context.Context, memberId int64, tenantId, username, sessionId string, sessionVersion int64, expireSeconds int) (string, error) {
	secret, err := jwtSigningSecret(ctx, "jwt.memberAccessSecret")
	if err != nil {
		return "", err
	}
	if sessionVersion <= 0 {
		return "", gerror.New("会员会话版本无效")
	}

	claims := MemberJwtClaims{
		MemberId:       memberId,
		TenantId:       tenantId,
		Username:       username,
		SessionId:      sessionId,
		SessionVersion: sessionVersion,
		Purpose:        "member",
		TokenType:      jwtTokenTypeMemberAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expireSeconds) * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    jwtIssuer,
			ID:        sessionId,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// ParseAccessToken 解析 AccessToken
func ParseAccessToken(ctx context.Context, tokenString string) (*JwtClaims, error) {
	secret, err := jwtSigningSecret(ctx, "jwt.accessSecret")
	if err != nil {
		return nil, err
	}
	claims := &JwtClaims{}
	token, err := parseJWT(tokenString, claims, secret)
	if err != nil {
		return nil, err
	}
	if token.Valid && claims.TokenType == jwtTokenTypeAccess && claims.UserId > 0 &&
		strings.TrimSpace(claims.TenantId) != "" && strings.TrimSpace(claims.Username) != "" &&
		strings.TrimSpace(claims.SessionId) != "" && claims.SessionVersion > 0 &&
		claims.ID == claims.SessionId && claims.IssuedAt != nil {
		return claims, nil
	}

	return nil, gerror.New("无效的 Token")
}

// ParseMemberAccessToken 解析前台会员 AccessToken。
func ParseMemberAccessToken(ctx context.Context, tokenString string) (*MemberJwtClaims, error) {
	secret, err := jwtSigningSecret(ctx, "jwt.memberAccessSecret")
	if err != nil {
		return nil, err
	}
	claims := &MemberJwtClaims{}
	token, err := parseJWT(tokenString, claims, secret)
	if err != nil {
		return nil, err
	}
	if token.Valid && claims.Purpose == "member" && claims.TokenType == jwtTokenTypeMemberAccess && claims.MemberId > 0 &&
		strings.TrimSpace(claims.TenantId) != "" && strings.TrimSpace(claims.Username) != "" &&
		strings.TrimSpace(claims.SessionId) != "" && claims.SessionVersion > 0 &&
		claims.ID == claims.SessionId && claims.IssuedAt != nil {
		return claims, nil
	}

	return nil, gerror.New("无效的会员 Token")
}
