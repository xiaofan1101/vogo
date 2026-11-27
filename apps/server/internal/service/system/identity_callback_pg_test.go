package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/security/directory"
	"vogo/internal/testutil/bizfixture"
)

const (
	callbackPlatformOrigin = "https://admin.platform.example"
	callbackOtherTenantID  = "callback_owner_test"
	callbackOtherDomain    = "tenant-b.example"
)

// callbackRejected 回调地址被归属校验拒绝（而不是其他原因失败）。
func callbackRejected(err error) bool {
	return err != nil && strings.Contains(err.Error(), "授权回调必须使用当前租户登记的域名")
}

func callbackOIDCSource(name, redirect string) model.IdentitySourceInput {
	cfg := directory.Config{Kind: "oidc", AppID: "app", Secret: "secret", IssuerURL: "https://id.example", RedirectURL: redirect,
		Federation: &directory.FederationConfig{AuthorizationURL: "https://id.example/authorize", TokenURL: "https://id.example/token", UserInfoURL: "https://id.example/me", Fields: directory.ClaimMapping{Subject: "/sub"}}}
	return model.IdentitySourceInput{Name: name, Kind: "oidc", Status: 2, SyncInterval: 300, StaleSeconds: 600, MaxRevokePercent: 20, Config: cfg}
}

func callbackSAMLSource(name, redirect, acs string) (model.IdentitySourceInput, error) {
	idp := directory.Config{Kind: "saml", Federation: &directory.FederationConfig{}}
	if err := directory.PrepareSAML(&idp); err != nil {
		return model.IdentitySourceInput{}, err
	}
	cfg := directory.Config{Kind: "saml", IssuerURL: "https://id.example", RedirectURL: redirect, Federation: &directory.FederationConfig{
		Fields: directory.ClaimMapping{Groups: "groups"},
		SAML:   directory.SAMLConfig{ACSURL: acs, SSOURL: "https://id.example/sso", IDPCert: idp.Federation.SAML.Certificate},
	}}
	return model.IdentitySourceInput{Name: name, Kind: "saml", Status: 2, SyncInterval: 300, StaleSeconds: 600, MaxRevokePercent: 20, Config: cfg}, nil
}

// 授权回调（OIDC redirect_uri、SAML ACS）的归属只按服务端登记的数据判断：请求 Host 由客户端控制，
// 伪造成外部域名也不能让指向该域名的回调通过保存校验；平台配置的前端地址、租户登记的域名不受请求 Host 影响。
func TestIdentityCallbackIgnoresForgedHostPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("g", 32))
	t.Setenv("VOGO_CORS_ALLOWED_ORIGINS", callbackPlatformOrigin+",https://"+callbackOtherDomain)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: "evil.example"})
		if _, err := IdentitySource().Save(ctx, callbackOIDCSource("forged oidc", "https://evil.example/auth/identity-callback")); !callbackRejected(err) {
			return fmt.Errorf("a forged Host let an external OIDC callback through: %v", err)
		}
		forgedACS, err := callbackSAMLSource("forged saml", callbackPlatformOrigin+"/auth/identity-callback", "https://evil.example"+directory.SAMLACSPath)
		if err != nil {
			return err
		}
		if _, err := IdentitySource().Save(ctx, forgedACS); !callbackRejected(err) {
			return fmt.Errorf("a forged Host let an external SAML ACS through: %v", err)
		}
		// 平台配置的前端地址属于平台租户，与本次请求的 Host 无关。
		if _, err := IdentitySource().Save(ctx, callbackOIDCSource("platform oidc", callbackPlatformOrigin+"/auth/identity-callback")); err != nil {
			return fmt.Errorf("the configured platform origin was rejected: %w", err)
		}
		platformSAML, err := callbackSAMLSource("platform saml", callbackPlatformOrigin+"/auth/identity-callback", callbackPlatformOrigin+directory.SAMLACSPath)
		if err != nil {
			return err
		}
		if _, err := IdentitySource().Save(ctx, platformSAML); err != nil {
			return fmt.Errorf("the configured platform SAML ACS was rejected: %w", err)
		}
		// 平台租户在租户表登记了域名时，该域名下的回调可用。
		if _, err := tx.Exec("UPDATE public.tenant SET domain = 'sso.platform.example' WHERE id = 'default'"); err != nil {
			return err
		}
		if _, err := IdentitySource().Save(ctx, callbackOIDCSource("registered oidc", "https://sso.platform.example:8443/auth/identity-callback")); err != nil {
			return fmt.Errorf("the platform tenant's registered domain was rejected: %w", err)
		}
		// 其他租户登记的域名即使出现在平台的前端地址配置里，也不属于平台租户。
		if _, err := tx.Exec("INSERT INTO public.tenant (id, name, domain) VALUES ($1, '回调归属测试', $2)", callbackOtherTenantID, callbackOtherDomain); err != nil {
			return err
		}
		if _, err := IdentitySource().Save(ctx, callbackOIDCSource("other tenant oidc", "https://"+callbackOtherDomain+"/auth/identity-callback")); !callbackRejected(err) {
			return fmt.Errorf("another tenant's domain was accepted as a platform callback: %v", err)
		}
		return nil
	})
}

// 普通租户的回调只能落在自己登记的域名上：平台配置的前端地址属于平台租户，外部域名和其他租户的域名都不行；
// 平台租户的回调地址既不在登记的域名上、也不在部署配置的前端地址里时拒绝。
func TestIdentityCallbackOwnershipPostgres(t *testing.T) {
	t.Setenv("VOGO_CORS_ALLOWED_ORIGINS", callbackPlatformOrigin)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = bizctx.WithValues(ctx, bizctx.Values{Host: callbackOtherDomain})
		if _, err := tx.Exec("INSERT INTO public.tenant (id, name, domain) VALUES ($1, '回调归属测试', $2)", callbackOtherTenantID, callbackOtherDomain); err != nil {
			return err
		}
		cases := []struct {
			tenant, target string
			trusted        bool
		}{
			{callbackOtherTenantID, "https://" + callbackOtherDomain + "/auth/identity-callback", true},
			{callbackOtherTenantID, "https://TENANT-B.example:8443" + directory.SAMLACSPath, true},
			{callbackOtherTenantID, callbackPlatformOrigin + "/auth/identity-callback", false},
			{callbackOtherTenantID, "https://evil.example/auth/identity-callback", false},
			{consts.DefaultTenantId, "https://" + callbackOtherDomain + "/auth/identity-callback", false},
			{consts.DefaultTenantId, callbackPlatformOrigin + "/auth/identity-callback", true},
			{consts.DefaultTenantId, callbackPlatformOrigin + ":8443/auth/identity-callback", false},
			{consts.DefaultTenantId, "https://evil.example/auth/identity-callback", false},
			{consts.DefaultTenantId, "ftp://admin.platform.example/auth/identity-callback", false},
			{consts.DefaultTenantId, "http://[::1/auth/identity-callback", false},
		}
		for _, c := range cases {
			err := identityCallbackTrustedTx(ctx, tx, c.tenant, c.target)
			if c.trusted && err != nil {
				return fmt.Errorf("%s: callback %s rejected: %w", c.tenant, c.target, err)
			}
			if !c.trusted && !callbackRejected(err) {
				return fmt.Errorf("%s: callback %s accepted or failed for another reason: %v", c.tenant, c.target, err)
			}
		}
		t.Setenv("VOGO_CORS_ALLOWED_ORIGINS", "")
		if err := identityCallbackTrustedTx(ctx, tx, consts.DefaultTenantId, callbackPlatformOrigin+"/auth/identity-callback"); !callbackRejected(err) {
			return fmt.Errorf("a platform tenant without a registered domain or configured origin accepted a callback: %v", err)
		}
		return nil
	})
}
