package memberoauth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"math/big"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func appleSecret(cfg Config) (string, error) {
	key, err := jwt.ParseECPrivateKeyFromPEM([]byte(cfg.PrivateKey))
	if err != nil || cfg.TeamID == "" || cfg.KeyID == "" {
		return "", ErrAuthorization
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{Issuer: cfg.TeamID, Subject: cfg.ClientID, Audience: jwt.ClaimStrings{"https://appleid.apple.com"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(5 * time.Minute))})
	token.Header["kid"] = cfg.KeyID
	signed, err := token.SignedString(key)
	if err != nil {
		return "", ErrAuthorization
	}
	return signed, nil
}

func (c *Client) oidc(ctx context.Context, cfg Config, code, nonce string) (Identity, error) {
	endpoint := "https://oauth2.googleapis.com/token"
	secret := cfg.ClientSecret
	if cfg.Provider == "apple" {
		endpoint = "https://appleid.apple.com/auth/token"
		var err error
		secret, err = appleSecret(cfg)
		if err != nil {
			return Identity{}, err
		}
	}
	var token struct {
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
		AccessToken  string `json:"access_token"`
		Error        string `json:"error"`
	}
	err := c.request(ctx, "POST", endpoint, url.Values{"client_id": {cfg.ClientID}, "client_secret": {secret}, "code": {code}, "redirect_uri": {cfg.CallbackURL}, "grant_type": {"authorization_code"}}, "", &token)
	if err != nil || token.Error != "" || token.IDToken == "" || nonce == "" {
		return Identity{}, ErrAuthorization
	}
	claims, err := c.verifyJWT(ctx, cfg, token.IDToken)
	if err != nil {
		return Identity{}, err
	}
	claimNonce, _ := claims["nonce"].(string)
	if !Equal(nonce, claimNonce) {
		return Identity{}, ErrAuthorization
	}
	sub, _ := claims.GetSubject()
	name, _ := claims["name"].(string)
	email, _ := claims["email"].(string)
	identity := Identity{Subject: sub, Nickname: name, Email: email}
	if cfg.Provider == "apple" {
		identity.RevokeToken = token.RefreshToken
		if identity.RevokeToken == "" {
			identity.RevokeToken = token.AccessToken
		}
		if identity.RevokeToken == "" {
			return Identity{}, ErrAuthorization
		}
	}
	return identity, nil
}

func (c *Client) verifyJWT(ctx context.Context, cfg Config, raw string) (jwt.MapClaims, error) {
	return c.verifyJWTPolicy(ctx, cfg, raw, false)
}
func (c *Client) verifyJWTPolicy(ctx context.Context, cfg Config, raw string, event bool) (jwt.MapClaims, error) {
	issuer := "https://accounts.google.com"
	endpoint := "https://www.googleapis.com/oauth2/v3/certs"
	if cfg.Provider == "apple" {
		issuer = "https://appleid.apple.com"
		endpoint = "https://appleid.apple.com/auth/keys"
	} else if cfg.Provider != "google" {
		return nil, ErrAuthorization
	}
	if len(raw) > 32768 {
		return nil, ErrAuthorization
	}
	options := []jwt.ParserOption{jwt.WithValidMethods([]string{"RS256"}), jwt.WithAudience(cfg.ClientID), jwt.WithIssuedAt(), jwt.WithLeeway(30 * time.Second)}
	if !event {
		options = append(options, jwt.WithExpirationRequired())
	}
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" || len(kid) > 256 || token.Method.Alg() != "RS256" {
			return nil, ErrAuthorization
		}
		var keys struct {
			Keys []struct {
				Kty string `json:"kty"`
				Kid string `json:"kid"`
				Alg string `json:"alg"`
				Use string `json:"use"`
				N   string `json:"n"`
				E   string `json:"e"`
			} `json:"keys"`
		}
		if c.request(ctx, "GET", endpoint, nil, "", &keys) != nil || len(keys.Keys) > 32 {
			return nil, ErrAuthorization
		}
		for _, k := range keys.Keys {
			if k.Kid != kid || k.Kty != "RSA" || k.Alg != "RS256" || (k.Use != "" && k.Use != "sig") {
				continue
			}
			n, ne := base64.RawURLEncoding.DecodeString(k.N)
			e, ee := base64.RawURLEncoding.DecodeString(k.E)
			if ne != nil || ee != nil || len(n) < 256 || len(n) > 1024 || len(e) == 0 || len(e) > 4 {
				return nil, ErrAuthorization
			}
			exponent := new(big.Int).SetBytes(e).Int64()
			if exponent < 3 || exponent > 2147483647 || exponent%2 == 0 {
				return nil, ErrAuthorization
			}
			return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(exponent)}, nil
		}
		return nil, ErrAuthorization
	}, options...)
	if err != nil {
		return nil, ErrAuthorization
	}
	actualIssuer, issuerErr := claims.GetIssuer()
	if issuerErr != nil || (actualIssuer != issuer && !(cfg.Provider == "google" && actualIssuer == "accounts.google.com")) {
		return nil, ErrAuthorization
	}
	if azp, ok := claims["azp"]; ok && azp != cfg.ClientID {
		return nil, ErrAuthorization
	}
	audience, err := claims.GetAudience()
	if err != nil || (len(audience) > 1 && claims["azp"] != cfg.ClientID) {
		return nil, ErrAuthorization
	}
	return claims, nil
}

func (c *Client) RevokeApple(ctx context.Context, cfg Config, token string) error {
	if cfg.Provider != "apple" || token == "" {
		return ErrAuthorization
	}
	secret, err := appleSecret(cfg)
	if err != nil {
		return err
	}
	// Apple's revoke endpoint is idempotent and returns HTTP 200 with an empty body.
	if c.request(ctx, "POST", "https://appleid.apple.com/auth/revoke", url.Values{"client_id": {cfg.ClientID}, "client_secret": {secret}, "token": {token}}, "", nil) != nil {
		return ErrAuthorization
	}
	return nil
}

func (c *Client) AppleEvent(ctx context.Context, cfg Config, raw string) (jwt.MapClaims, error) {
	if cfg.Provider != "apple" {
		return nil, ErrAuthorization
	}
	cfg.ClientID = cfg.PrimaryAppID
	if cfg.ClientID == "" {
		return nil, ErrAuthorization
	}
	return c.verifyJWTPolicy(ctx, cfg, raw, true)
}
