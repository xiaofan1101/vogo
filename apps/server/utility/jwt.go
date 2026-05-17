package utility

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/golang-jwt/jwt/v5"
)

// JwtClaims JWT 载荷
type JwtClaims struct {
	UserId    int64   `json:"userId"`
	TenantId  string  `json:"tenantId"`
	Username  string  `json:"username"`
	RoleIds   []int64 `json:"roleIds"`
	SessionId string  `json:"sessionId"`
	jwt.RegisteredClaims
}

// GenerateAccessToken 生成 AccessToken
func GenerateAccessToken(ctx context.Context, userId int64, tenantId, username string, roleIds []int64, sessionId string) (string, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.accessSecret")
	expire, _ := g.Cfg().Get(ctx, "jwt.accessExpire", 7200)

	claims := JwtClaims{
		UserId:    userId,
		TenantId:  tenantId,
		Username:  username,
		RoleIds:   roleIds,
		SessionId: sessionId,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expire.Int()) * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "vogo",
			ID:        sessionId,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret.String()))
}

// GenerateRefreshToken 生成 RefreshToken
func GenerateRefreshToken(ctx context.Context, userId int64, tenantId, sessionId string) (string, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.refreshSecret")
	expire, _ := g.Cfg().Get(ctx, "jwt.refreshExpire", 604800)

	claims := jwt.RegisteredClaims{
		Subject:   fmt.Sprintf("%d", userId),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expire.Int()) * time.Second)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		Issuer:    "vogo",
		Audience:  jwt.ClaimStrings{tenantId},
		ID:        sessionId,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret.String()))
}

// ParseAccessToken 解析 AccessToken
func ParseAccessToken(ctx context.Context, tokenString string) (*JwtClaims, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.accessSecret")

	token, err := jwt.ParseWithClaims(tokenString, &JwtClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret.String()), nil
	})
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*JwtClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, fmt.Errorf("无效的 Token")
}

// ParseRefreshToken 解析 RefreshToken
func ParseRefreshToken(ctx context.Context, tokenString string) (*jwt.RegisteredClaims, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.refreshSecret")

	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret.String()), nil
	})
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*jwt.RegisteredClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, fmt.Errorf("无效的 RefreshToken")
}
