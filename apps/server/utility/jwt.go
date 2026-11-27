package utility

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"
	"github.com/golang-jwt/jwt/v5"
)

const (
	jwtIssuer                    = "vogo"
	jwtTokenTypeAccess           = "access"
	jwtTokenTypeRefresh          = "refresh"
	jwtTokenTypeMemberAccess     = "member_access"
	defaultAccessExpireSeconds   = 7200
	defaultRefreshExpireSeconds  = 604800
	minimumProductJWTSecretBytes = 32

	repositoryDefaultJWTAccessSecret       = "vogo-access-secret-key-change-in-production"
	repositoryDefaultJWTRefreshSecret      = "vogo-refresh-secret-key-change-in-production"
	repositoryDefaultJWTMemberAccessSecret = "vogo-member-access-secret-key-change-in-production"
	attachmentDownloadSigningKeyDomain     = "vogo/jwt-access-derived-key/attachment-download/v1"
)

// startupSecrets 是启动时校验的签名密钥：三个 JWT 密钥和开放接口凭据签名密钥。
type startupSecrets struct {
	access            string
	refresh           string
	memberAccess      string
	openAPICredential string
}

// JwtClaims JWT 载荷
type JwtClaims struct {
	UserId         int64   `json:"userId"`
	TenantId       string  `json:"tenantId"`
	Username       string  `json:"username"`
	RoleIds        []int64 `json:"roleIds"`
	SessionId      string  `json:"sessionId"`
	SessionVersion int64   `json:"sessionVersion"`
	TokenType      string  `json:"tokenType"`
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

// RefreshJwtClaims 刷新令牌载荷，TokenType 用于隔离 AccessToken 和 RefreshToken。
type RefreshJwtClaims struct {
	SessionVersion int64  `json:"sessionVersion"`
	TokenType      string `json:"tokenType"`
	jwt.RegisteredClaims
}

// ValidateStartupSecurity 校验签名密钥（JWT、开放接口凭据）与数据库角色启动配置。
func ValidateStartupSecurity(ctx context.Context) error {
	secrets, err := loadStartupSecrets(ctx)
	if err != nil {
		return err
	}
	mode := gmode.Mode()
	if err = validateStartupSecretsForMode(mode, secrets); err != nil {
		return err
	}
	return validateCurrentDatabaseRole(ctx, mode)
}

func loadStartupSecrets(ctx context.Context) (startupSecrets, error) {
	access, err := jwtConfigString(ctx, "jwt.accessSecret")
	if err != nil {
		return startupSecrets{}, err
	}
	refresh, err := jwtConfigString(ctx, "jwt.refreshSecret")
	if err != nil {
		return startupSecrets{}, err
	}
	memberAccess, err := jwtConfigString(ctx, "jwt.memberAccessSecret")
	if err != nil {
		return startupSecrets{}, err
	}
	openAPICredential, err := jwtConfigString(ctx, openAPICredentialSecretKey)
	if err != nil {
		return startupSecrets{}, err
	}
	return startupSecrets{access: access, refresh: refresh, memberAccess: memberAccess, openAPICredential: openAPICredential}, nil
}

func jwtConfigString(ctx context.Context, key string) (string, error) {
	value, err := g.Cfg().Get(ctx, key, "")
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败: %w", key, err)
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
		{key: "jwt.refreshSecret", value: secrets.refresh, defaultValue: repositoryDefaultJWTRefreshSecret},
		{key: "jwt.memberAccessSecret", value: secrets.memberAccess, defaultValue: repositoryDefaultJWTMemberAccessSecret},
		{key: openAPICredentialSecretKey, value: secrets.openAPICredential, defaultValue: repositoryDefaultOpenAPICredentialSecret},
	}
	for _, item := range configured {
		if strings.TrimSpace(item.value) == "" {
			return fmt.Errorf("%s 不能为空", item.key)
		}
	}
	if !isProductMode(mode) {
		return nil
	}
	for _, item := range configured {
		if strings.TrimSpace(item.value) == item.defaultValue {
			return fmt.Errorf("生产模式必须覆盖仓库默认的 %s", item.key)
		}
		if len([]byte(strings.TrimSpace(item.value))) < minimumProductJWTSecretBytes {
			return fmt.Errorf("生产模式的 %s 长度不能少于 %d 字节", item.key, minimumProductJWTSecretBytes)
		}
	}
	for i := range configured {
		for j := i + 1; j < len(configured); j++ {
			if strings.TrimSpace(configured[i].value) == strings.TrimSpace(configured[j].value) {
				return fmt.Errorf("生产模式的 %s 与 %s 必须使用不同密钥", configured[i].key, configured[j].key)
			}
		}
	}
	return nil
}

func isProductMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "product", "production":
		return true
	default:
		return false
	}
}

func jwtSigningSecret(ctx context.Context, key string) ([]byte, error) {
	secret, err := jwtConfigString(ctx, key)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(secret) == "" {
		return nil, fmt.Errorf("%s 不能为空", key)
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

func parseJWT(tokenString string, claims jwt.Claims, secret []byte) (*jwt.Token, error) {
	return jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("不允许的 JWT 签名算法")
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
func GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx context.Context, userId int64, tenantId, username string, roleIds []int64, sessionId string, sessionVersion int64, expireSeconds int) (string, error) {
	secret, err := jwtSigningSecret(ctx, "jwt.accessSecret")
	if err != nil {
		return "", err
	}
	if sessionVersion <= 0 {
		return "", fmt.Errorf("会话版本无效")
	}
	if expireSeconds <= 0 {
		expireSeconds = defaultAccessExpireSeconds
	}
	claims := JwtClaims{
		UserId:         userId,
		TenantId:       tenantId,
		Username:       username,
		RoleIds:        roleIds,
		SessionId:      sessionId,
		SessionVersion: sessionVersion,
		TokenType:      jwtTokenTypeAccess,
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
		return "", fmt.Errorf("会员会话版本无效")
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

// GenerateRefreshTokenWithSessionVersionAndExpireSeconds 生成绑定数据库会话版本的 RefreshToken。
func GenerateRefreshTokenWithSessionVersionAndExpireSeconds(ctx context.Context, userId int64, tenantId, sessionId string, sessionVersion int64, expireSeconds int) (string, error) {
	secret, err := jwtSigningSecret(ctx, "jwt.refreshSecret")
	if err != nil {
		return "", err
	}
	if sessionVersion <= 0 {
		return "", fmt.Errorf("会话版本无效")
	}
	if expireSeconds <= 0 {
		expireSeconds = defaultRefreshExpireSeconds
	}
	claims := RefreshJwtClaims{
		SessionVersion: sessionVersion,
		TokenType:      jwtTokenTypeRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprintf("%d", userId),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expireSeconds) * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    jwtIssuer,
			Audience:  jwt.ClaimStrings{tenantId},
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

	return nil, fmt.Errorf("无效的 Token")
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

	return nil, fmt.Errorf("无效的会员 Token")
}

// ParseRefreshToken 解析 RefreshToken
func ParseRefreshToken(ctx context.Context, tokenString string) (*RefreshJwtClaims, error) {
	secret, err := jwtSigningSecret(ctx, "jwt.refreshSecret")
	if err != nil {
		return nil, err
	}
	claims := &RefreshJwtClaims{}
	token, err := parseJWT(tokenString, claims, secret)
	if err != nil {
		return nil, err
	}
	userID, subjectErr := strconv.ParseInt(strings.TrimSpace(claims.Subject), 10, 64)
	if token.Valid && claims.TokenType == jwtTokenTypeRefresh && subjectErr == nil && userID > 0 &&
		len(claims.Audience) == 1 && strings.TrimSpace(claims.Audience[0]) != "" &&
		strings.TrimSpace(claims.ID) != "" && claims.SessionVersion > 0 && claims.IssuedAt != nil {
		return claims, nil
	}

	return nil, fmt.Errorf("无效的 RefreshToken")
}
