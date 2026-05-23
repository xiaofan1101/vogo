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

// MemberJwtClaims 前台会员 JWT 载荷。
type MemberJwtClaims struct {
	MemberId  int64  `json:"memberId"`
	TenantId  string `json:"tenantId"`
	Username  string `json:"username"`
	SessionId string `json:"sessionId"`
	Purpose   string `json:"purpose"`
	jwt.RegisteredClaims
}

// GenerateAccessToken 生成 AccessToken
func GenerateAccessToken(ctx context.Context, userId int64, tenantId, username string, roleIds []int64, sessionId string) (string, error) {
	expire, _ := g.Cfg().Get(ctx, "jwt.accessExpire", 7200)
	return GenerateAccessTokenWithExpireSeconds(ctx, userId, tenantId, username, roleIds, sessionId, expire.Int())
}

func GenerateAccessTokenWithExpireSeconds(ctx context.Context, userId int64, tenantId, username string, roleIds []int64, sessionId string, expireSeconds int) (string, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.accessSecret")
	if expireSeconds <= 0 {
		expireSeconds = 7200
	}
	claims := JwtClaims{
		UserId:    userId,
		TenantId:  tenantId,
		Username:  username,
		RoleIds:   roleIds,
		SessionId: sessionId,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expireSeconds) * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "vogo",
			ID:        sessionId,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret.String()))
}

// GenerateMemberAccessToken 生成前台会员 AccessToken。
func GenerateMemberAccessToken(ctx context.Context, memberId int64, tenantId, username, sessionId string) (string, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.memberAccessSecret", "")
	if secret.String() == "" {
		secret, _ = g.Cfg().Get(ctx, "jwt.accessSecret")
	}
	expire, _ := g.Cfg().Get(ctx, "jwt.memberAccessExpire", 7200)

	claims := MemberJwtClaims{
		MemberId:  memberId,
		TenantId:  tenantId,
		Username:  username,
		SessionId: sessionId,
		Purpose:   "member",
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
	expire, _ := g.Cfg().Get(ctx, "jwt.refreshExpire", 604800)
	return GenerateRefreshTokenWithExpireSeconds(ctx, userId, tenantId, sessionId, expire.Int())
}

func GenerateRefreshTokenWithExpireSeconds(ctx context.Context, userId int64, tenantId, sessionId string, expireSeconds int) (string, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.refreshSecret")
	if expireSeconds <= 0 {
		expireSeconds = 604800
	}
	claims := jwt.RegisteredClaims{
		Subject:   fmt.Sprintf("%d", userId),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expireSeconds) * time.Second)),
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

// ParseMemberAccessToken 解析前台会员 AccessToken。
func ParseMemberAccessToken(ctx context.Context, tokenString string) (*MemberJwtClaims, error) {
	secret, _ := g.Cfg().Get(ctx, "jwt.memberAccessSecret", "")
	if secret.String() == "" {
		secret, _ = g.Cfg().Get(ctx, "jwt.accessSecret")
	}

	token, err := jwt.ParseWithClaims(tokenString, &MemberJwtClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret.String()), nil
	})
	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*MemberJwtClaims); ok && token.Valid && claims.Purpose == "member" {
		return claims, nil
	}

	return nil, fmt.Errorf("无效的会员 Token")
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
