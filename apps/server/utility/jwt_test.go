package utility

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/test/gtest"
	"github.com/golang-jwt/jwt/v5"
)

func TestAttachmentDownloadSigningKeyUsesExplicitDomainSeparation(t *testing.T) {
	ctx := gctx.New()
	key, err := AttachmentDownloadSigningKey(ctx)
	if err != nil {
		t.Fatalf("derive attachment key: %v", err)
	}
	master := configuredJWTSecret(t, ctx, "jwt.accessSecret")
	mac := hmac.New(sha256.New, master)
	_, _ = mac.Write([]byte(attachmentDownloadSigningKeyDomain))
	want := mac.Sum(nil)
	if !hmac.Equal(key, want) {
		t.Fatal("attachment key is not derived in the expected domain")
	}
	if hmac.Equal(key, master) {
		t.Fatal("attachment signing must not reuse the raw JWT access key")
	}
}

func configuredJWTSecret(t *testing.T, ctx context.Context, key string) []byte {
	t.Helper()
	value, err := g.Cfg().Get(ctx, key)
	if err != nil || value.IsEmpty() {
		t.Fatalf("missing test JWT secret %q", key)
	}
	return []byte(value.String())
}

func signAccessTokenForTest(t *testing.T, ctx context.Context, method jwt.SigningMethod, issuer, tokenType string) string {
	t.Helper()
	return signAccessClaimsForTest(t, ctx, method, JwtClaims{
		UserId:         1001,
		TenantId:       "tenant_a",
		Username:       "alice",
		SessionId:      "session-123",
		SessionVersion: 1,
		TokenType:      tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    issuer,
			ID:        "session-123",
		},
	})
}

func signAccessClaimsForTest(t *testing.T, ctx context.Context, method jwt.SigningMethod, claims JwtClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(method, claims)
	signed, err := token.SignedString(configuredJWTSecret(t, ctx, "jwt.accessSecret"))
	if err != nil {
		t.Fatalf("sign test token: %v", err)
	}
	return signed
}

func signRefreshTokenForTest(t *testing.T, ctx context.Context, tokenType string) string {
	t.Helper()
	return signRefreshClaimsForTest(t, ctx, RefreshJwtClaims{
		SessionVersion: 1,
		TokenType:      tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "1001",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    jwtIssuer,
			Audience:  jwt.ClaimStrings{"tenant_a"},
			ID:        "session-123",
		},
	})
}

func signRefreshClaimsForTest(t *testing.T, ctx context.Context, claims RefreshJwtClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(configuredJWTSecret(t, ctx, "jwt.refreshSecret"))
	if err != nil {
		t.Fatalf("sign test refresh token: %v", err)
	}
	return signed
}

func signMemberTokenForTest(t *testing.T, ctx context.Context, tokenType string) string {
	t.Helper()
	return signMemberClaimsForTest(t, ctx, MemberJwtClaims{
		MemberId:       11,
		TenantId:       "tenant_a",
		Username:       "alice",
		SessionId:      "session-123",
		SessionVersion: 1,
		Purpose:        "member",
		TokenType:      tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    jwtIssuer,
			ID:        "session-123",
		},
	})
}

func signMemberClaimsForTest(t *testing.T, ctx context.Context, claims MemberJwtClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(configuredJWTSecret(t, ctx, "jwt.memberAccessSecret"))
	if err != nil {
		t.Fatalf("sign test member token: %v", err)
	}
	return signed
}

func TestAccessTokenCarriesSessionId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := gctx.New()

		token, err := GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, 1001, "tenant_a", "alice", []int64{1, 2}, "session-123", 7, 60)
		t.AssertNil(err)

		claims, err := ParseAccessToken(ctx, token)
		t.AssertNil(err)
		t.Assert(claims.UserId, int64(1001))
		t.Assert(claims.TenantId, "tenant_a")
		t.Assert(claims.SessionId, "session-123")
		t.Assert(claims.SessionVersion, int64(7))
		t.Assert(claims.TokenType, jwtTokenTypeAccess)
	})
}

func TestRefreshTokenCarriesSessionId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := gctx.New()

		token, err := GenerateRefreshTokenWithSessionVersionAndExpireSeconds(ctx, 1001, "tenant_a", "session-123", 7, 60)
		t.AssertNil(err)

		claims, err := ParseRefreshToken(ctx, token)
		t.AssertNil(err)
		t.Assert(claims.Subject, "1001")
		t.Assert(claims.Audience[0], "tenant_a")
		t.Assert(claims.ID, "session-123")
		t.Assert(claims.SessionVersion, int64(7))
		t.Assert(claims.TokenType, jwtTokenTypeRefresh)
	})
}

func TestMemberAccessTokenRoundTrip(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		ctx := gctx.New()

		token, err := GenerateMemberAccessTokenWithSessionVersion(ctx, 11, "default", "alice", "session-1", 7, 7200)
		t.AssertNil(err)
		t.AssertNE(token, "")

		claims, err := ParseMemberAccessToken(ctx, token)
		t.AssertNil(err)
		t.Assert(claims.MemberId, int64(11))
		t.Assert(claims.TenantId, "default")
		t.Assert(claims.Username, "alice")
		t.Assert(claims.SessionId, "session-1")
		t.Assert(claims.SessionVersion, int64(7))
		t.Assert(claims.Purpose, "member")
		t.Assert(claims.TokenType, jwtTokenTypeMemberAccess)
	})
}

func TestTokenGenerationRejectsMissingSessionVersion(t *testing.T) {
	ctx := gctx.New()
	if _, err := GenerateAccessTokenWithSessionVersionAndExpireSeconds(ctx, 1, "default", "alice", nil, "session-1", 0, 60); err == nil {
		t.Fatal("access token without a database session version must be rejected")
	}
	if _, err := GenerateRefreshTokenWithSessionVersionAndExpireSeconds(ctx, 1, "default", "session-1", 0, 60); err == nil {
		t.Fatal("refresh token without a database session version must be rejected")
	}
	if _, err := GenerateMemberAccessTokenWithSessionVersion(ctx, 1, "default", "alice", "session-1", 0, 7200); err == nil {
		t.Fatal("member token without a database session version must be rejected")
	}
}

func TestParseAccessTokenRejectsUnexpectedAlgorithm(t *testing.T) {
	ctx := gctx.New()
	token := signAccessTokenForTest(t, ctx, jwt.SigningMethodHS384, jwtIssuer, jwtTokenTypeAccess)
	if _, err := ParseAccessToken(ctx, token); err == nil {
		t.Fatal("expected HS384 token to be rejected")
	}
}

func TestParseAccessTokenRejectsWrongIssuer(t *testing.T) {
	ctx := gctx.New()
	token := signAccessTokenForTest(t, ctx, jwt.SigningMethodHS256, "other-issuer", jwtTokenTypeAccess)
	if _, err := ParseAccessToken(ctx, token); err == nil {
		t.Fatal("expected token with wrong issuer to be rejected")
	}
}

func TestParseAccessTokenRejectsWrongTokenType(t *testing.T) {
	ctx := gctx.New()
	token := signAccessTokenForTest(t, ctx, jwt.SigningMethodHS256, jwtIssuer, jwtTokenTypeRefresh)
	if _, err := ParseAccessToken(ctx, token); err == nil {
		t.Fatal("expected refresh token type at access boundary to be rejected")
	}
}

func TestParseAccessTokenRejectsIncompleteIdentityClaims(t *testing.T) {
	ctx := gctx.New()
	validClaims := JwtClaims{
		UserId: 1001, TenantId: "tenant_a", Username: "alice", SessionId: "session-123", SessionVersion: 1, TokenType: jwtTokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), IssuedAt: jwt.NewNumericDate(time.Now()),
			Issuer: jwtIssuer, ID: "session-123",
		},
	}
	tests := []struct {
		name   string
		mutate func(*JwtClaims)
	}{
		{name: "missing user id", mutate: func(claims *JwtClaims) { claims.UserId = 0 }},
		{name: "missing tenant", mutate: func(claims *JwtClaims) { claims.TenantId = "" }},
		{name: "missing session", mutate: func(claims *JwtClaims) { claims.SessionId = "" }},
		{name: "missing session version", mutate: func(claims *JwtClaims) { claims.SessionVersion = 0 }},
		{name: "mismatched jwt id", mutate: func(claims *JwtClaims) { claims.ID = "other-session" }},
		{name: "missing issued at", mutate: func(claims *JwtClaims) { claims.IssuedAt = nil }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := validClaims
			test.mutate(&claims)
			token := signAccessClaimsForTest(t, ctx, jwt.SigningMethodHS256, claims)
			if _, err := ParseAccessToken(ctx, token); err == nil {
				t.Fatal("expected incomplete access token claims to be rejected")
			}
		})
	}
}

func TestParseRefreshTokenRejectsWrongTokenType(t *testing.T) {
	ctx := gctx.New()
	token := signRefreshTokenForTest(t, ctx, jwtTokenTypeAccess)
	if _, err := ParseRefreshToken(ctx, token); err == nil {
		t.Fatal("expected access token type at refresh boundary to be rejected")
	}
}

func TestParseRefreshTokenRejectsIncompleteIdentityClaims(t *testing.T) {
	ctx := gctx.New()
	validClaims := RefreshJwtClaims{
		SessionVersion: 1,
		TokenType:      jwtTokenTypeRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "1001",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    jwtIssuer,
			Audience:  jwt.ClaimStrings{"tenant_a"},
			ID:        "session-123",
		},
	}
	tests := []struct {
		name   string
		mutate func(*RefreshJwtClaims)
	}{
		{name: "missing tenant audience", mutate: func(claims *RefreshJwtClaims) { claims.Audience = nil }},
		{name: "multiple tenant audiences", mutate: func(claims *RefreshJwtClaims) { claims.Audience = jwt.ClaimStrings{"tenant_a", "tenant_b"} }},
		{name: "missing session id", mutate: func(claims *RefreshJwtClaims) { claims.ID = "" }},
		{name: "missing session version", mutate: func(claims *RefreshJwtClaims) { claims.SessionVersion = 0 }},
		{name: "missing issued at", mutate: func(claims *RefreshJwtClaims) { claims.IssuedAt = nil }},
		{name: "invalid user subject", mutate: func(claims *RefreshJwtClaims) { claims.Subject = "invalid" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := validClaims
			test.mutate(&claims)
			token := signRefreshClaimsForTest(t, ctx, claims)
			if _, err := ParseRefreshToken(ctx, token); err == nil {
				t.Fatal("expected incomplete refresh token claims to be rejected")
			}
		})
	}
}

func TestParseMemberAccessTokenRejectsWrongTokenType(t *testing.T) {
	ctx := gctx.New()
	token := signMemberTokenForTest(t, ctx, jwtTokenTypeAccess)
	if _, err := ParseMemberAccessToken(ctx, token); err == nil {
		t.Fatal("expected admin access token type at member boundary to be rejected")
	}
}

func TestParseMemberAccessTokenRejectsIncompleteIdentityClaims(t *testing.T) {
	ctx := gctx.New()
	validClaims := MemberJwtClaims{
		MemberId: 11, TenantId: "tenant_a", Username: "alice", SessionId: "session-123", SessionVersion: 1,
		Purpose: "member", TokenType: jwtTokenTypeMemberAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), IssuedAt: jwt.NewNumericDate(time.Now()),
			Issuer: jwtIssuer, ID: "session-123",
		},
	}
	tests := []struct {
		name   string
		mutate func(*MemberJwtClaims)
	}{
		{name: "missing member id", mutate: func(claims *MemberJwtClaims) { claims.MemberId = 0 }},
		{name: "missing tenant", mutate: func(claims *MemberJwtClaims) { claims.TenantId = "" }},
		{name: "missing session", mutate: func(claims *MemberJwtClaims) { claims.SessionId = "" }},
		{name: "missing session version", mutate: func(claims *MemberJwtClaims) { claims.SessionVersion = 0 }},
		{name: "mismatched jwt id", mutate: func(claims *MemberJwtClaims) { claims.ID = "other-session" }},
		{name: "missing issued at", mutate: func(claims *MemberJwtClaims) { claims.IssuedAt = nil }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := validClaims
			test.mutate(&claims)
			token := signMemberClaimsForTest(t, ctx, claims)
			if _, err := ParseMemberAccessToken(ctx, token); err == nil {
				t.Fatal("expected incomplete member token claims to be rejected")
			}
		})
	}
}

func TestValidateJWTSecretsForProductRejectsDefaultsAndEmptyValues(t *testing.T) {
	cases := []struct {
		name    string
		mode    string
		secrets startupSecrets
	}{
		{
			name: "default access secret",
			mode: "product",
			secrets: startupSecrets{
				access:            repositoryDefaultJWTAccessSecret,
				refresh:           "non-default-refresh-secret",
				memberAccess:      "non-default-member-secret",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
		{
			name: "production alias default refresh secret",
			mode: "production",
			secrets: startupSecrets{
				access:            "non-default-access-secret",
				refresh:           repositoryDefaultJWTRefreshSecret,
				memberAccess:      "non-default-member-secret",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
		{
			name: "default member access secret",
			mode: "product",
			secrets: startupSecrets{
				access:            "non-default-access-secret",
				refresh:           "non-default-refresh-secret",
				memberAccess:      repositoryDefaultJWTMemberAccessSecret,
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
		{
			name: "empty access secret",
			mode: "product",
			secrets: startupSecrets{
				refresh:           "non-default-refresh-secret",
				memberAccess:      "non-default-member-secret",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
		{
			name: "empty member access secret",
			mode: "product",
			secrets: startupSecrets{
				access:            "non-default-access-secret",
				refresh:           "non-default-refresh-secret",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
		{
			name: "empty refresh secret",
			mode: "product",
			secrets: startupSecrets{
				access:            "non-default-access-secret",
				memberAccess:      "non-default-member-secret",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateStartupSecretsForMode(tc.mode, tc.secrets); err == nil {
				t.Fatal("expected unsafe production JWT configuration to be rejected")
			}
		})
	}
}

func TestValidateJWTSecretsAllowsDistinctNonDefaultProductValues(t *testing.T) {
	err := validateStartupSecretsForMode("product", startupSecrets{
		access:            "access-secret-managed-outside-the-repository",
		refresh:           "refresh-secret-managed-outside-the-repository",
		memberAccess:      "member-secret-managed-outside-the-repository",
		openAPICredential: "open-api-secret-managed-outside-the-repository",
	})
	if err != nil {
		t.Fatalf("expected non-default product secrets to pass: %v", err)
	}
}

func TestValidateJWTSecretsForProductRejectsWeakOrReusedValues(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		secrets startupSecrets
	}{
		{
			name: "short access secret",
			secrets: startupSecrets{
				access:            "too-short",
				refresh:           "refresh-secret-managed-outside-repository-123",
				memberAccess:      "member-secret-managed-outside-repository-1234",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
		{
			name: "access and refresh reuse",
			secrets: startupSecrets{
				access:            "shared-secret-managed-outside-repository-12345",
				refresh:           "shared-secret-managed-outside-repository-12345",
				memberAccess:      "member-secret-managed-outside-repository-1234",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
		{
			name: "default open API credential secret",
			secrets: startupSecrets{
				access:            "access-secret-managed-outside-the-repository",
				refresh:           "refresh-secret-managed-outside-the-repository",
				memberAccess:      "member-secret-managed-outside-the-repository",
				openAPICredential: repositoryDefaultOpenAPICredentialSecret,
			},
		},
		{
			name: "open API credential secret reuses the access secret",
			secrets: startupSecrets{
				access:            "shared-secret-managed-outside-repository-12345",
				refresh:           "refresh-secret-managed-outside-the-repository",
				memberAccess:      "member-secret-managed-outside-the-repository",
				openAPICredential: "shared-secret-managed-outside-repository-12345",
			},
		},
		{
			name: "member and access reuse",
			secrets: startupSecrets{
				access:            "shared-secret-managed-outside-repository-12345",
				refresh:           "refresh-secret-managed-outside-repository-123",
				memberAccess:      "shared-secret-managed-outside-repository-12345",
				openAPICredential: "open-api-secret-managed-outside-the-repository",
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if err := validateStartupSecretsForMode("product", testCase.secrets); err == nil {
				t.Fatal("expected weak production JWT secrets to be rejected")
			}
		})
	}
}
