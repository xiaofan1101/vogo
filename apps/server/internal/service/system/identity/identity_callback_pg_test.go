package identity

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/requestorigin"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemcredential "vogo/internal/service/system/credential"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

const (
	callbackPlatformOrigin = "https://admin.platform.example"
	callbackOtherTenantID  = "callback_owner_test"
	callbackOtherDomain    = "tenant-b.example"
)

// callbackRejected 保存身份源时回调地址被归属校验拒绝（而不是其他原因失败），管理员看到具体原因。
func callbackRejected(err error) bool {
	return err != nil && strings.Contains(err.Error(), "授权回调必须使用当前租户登记的域名")
}

// loginCallbackRejected 登录入口（发起、SAML 跳转、兑换）因回调地址失效被拒绝：登录用户只看到通用提示，不暴露归属规则。
func loginCallbackRejected(err error) bool {
	return err != nil && err.Error() == i18n.Text(i18n.Default, identityCallbackUntrustedKey, nil)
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

// useAllowedOrigins 把后台配置的跨域白名单（平台的前端地址）换成 origins，测试结束恢复。
func useAllowedOrigins(t *testing.T, origins ...string) {
	t.Helper()
	ctx := context.Background()
	previous := requestorigin.ConfiguredOrigins()
	requestorigin.SetConfiguredOrigins(ctx, origins)
	t.Cleanup(func() { requestorigin.SetConfiguredOrigins(ctx, previous) })
}

// 授权回调（OIDC redirect_uri、SAML ACS）的归属只按服务端登记的数据判断：请求 Host 由客户端控制，
// 伪造成外部域名也不能让指向该域名的回调通过保存校验；平台配置的前端地址、租户登记的域名不受请求 Host 影响。
func TestIdentityCallbackIgnoresForgedHostPostgres(t *testing.T) {
	useAllowedOrigins(t, callbackPlatformOrigin, "https://"+callbackOtherDomain)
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
// 平台租户的回调地址既不在登记的域名上、也不在后台跨域白名单里时拒绝。
func TestIdentityCallbackOwnershipPostgres(t *testing.T) {
	useAllowedOrigins(t, callbackPlatformOrigin)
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
		useAllowedOrigins(t)
		if err := identityCallbackTrustedTx(ctx, tx, consts.DefaultTenantId, callbackPlatformOrigin+"/auth/identity-callback"); !callbackRejected(err) {
			return fmt.Errorf("a platform tenant without a registered domain or configured origin accepted a callback: %v", err)
		}
		return nil
	})
}

// 本机来源的回调地址只在开发模式下算平台租户的前端地址（本地前端开发不用配置跨域白名单）：普通租户不行；
// 生产模式下即使跨域白名单里有本机地址（例如从开发库恢复的数据）也拒绝，授权码不会送到用户本机上的任意程序。
func TestIdentityCallbackLoopbackOnlyInDevelopmentPostgres(t *testing.T) {
	const callback = "http://localhost:5666/auth/identity-callback"
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		defer gmode.Set(gmode.Mode())
		gmode.Set(gmode.DEVELOP)
		useAllowedOrigins(t)
		if err := identityCallbackTrustedTx(ctx, tx, consts.DefaultTenantId, callback); err != nil {
			return fmt.Errorf("development mode must accept a loopback callback for the platform tenant: %w", err)
		}
		if err := identityCallbackTrustedTx(ctx, tx, callbackOtherTenantID, callback); !callbackRejected(err) {
			return fmt.Errorf("a loopback callback must not belong to an ordinary tenant: %v", err)
		}
		gmode.Set(gmode.PRODUCT)
		useAllowedOrigins(t, "http://localhost:5666")
		if err := identityCallbackTrustedTx(ctx, tx, consts.DefaultTenantId, callback); !callbackRejected(err) {
			return fmt.Errorf("production mode must reject a loopback callback even if it is in the allowlist: %v", err)
		}
		return nil
	})
}

// callbackPlatformDomain 测试里登记给平台租户的域名，不在后台跨域白名单里，只因租户登记而可信。
const callbackPlatformDomain = "sso.platform.example"

// callbackLoginContext 匿名发起企业登录的上下文：每次用不同的来源 IP，Redis 由各测试共用，不能互相占满限流额度。
func callbackLoginContext(ctx context.Context) context.Context {
	id := snowflake.GenID()
	return bizctx.WithValues(ctx, bizctx.Values{ClientIP: fmt.Sprintf("198.19.%d.%d", id%250, id/250%250)})
}

// callbackOAuthLogin 已启用的 OAuth 2.0 身份源：授权地址在本地拼接，发起登录不访问 IdP，结果不受网络影响。
func callbackOAuthLogin(name, redirect string) model.IdentitySourceInput {
	in := callbackOIDCSource(name, redirect)
	in.Kind, in.Config.Kind, in.Status = "oauth2", "oauth2", 1
	in.Config.Federation.Fields.Subject = "/id"
	return in
}

// callbackSAMLLogin 已启用的 SAML 身份源：AuthnRequest 在本地签名，发起登录不访问 IdP。
func callbackSAMLLogin(name, redirect, acs string) (model.IdentitySourceInput, error) {
	in, err := callbackSAMLSource(name, redirect, acs)
	in.Status = 1
	return in, err
}

func registerCallbackDomain(tx gdb.TX, tenant, domain string) error {
	_, err := tx.Exec("UPDATE public.tenant SET domain = NULLIF($1, '') WHERE id = $2", domain, tenant)
	return err
}

// authorizeRejectedByCallback 发起企业登录必须被回调归属校验拒绝（通用的配置失效提示，不是凭据错误），且不留下登录票据。
func authorizeRejectedByCallback(ctx context.Context, tx gdb.TX, id int64) error {
	location, browser, err := IdentitySource().Authorize(ctx, id)
	if !loginCallbackRejected(err) {
		return fmt.Errorf("login started although the saved callback no longer belongs to the tenant: location=%q err=%v", location, err)
	}
	if location != "" || browser != "" {
		return fmt.Errorf("a rejected login still returned an authorization location or browser nonce")
	}
	n, err := dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: consts.DefaultTenantId, SourceId: id}).Count()
	if err != nil {
		return err
	}
	if n != 0 {
		return fmt.Errorf("a rejected login left %d login tickets", n)
	}
	return nil
}

// 回调地址只在保存时校验过：之后租户域名被修改、删除或转给其他租户，后台跨域白名单去掉了前端地址，
// 已保存的回调就不再属于该租户。发起企业登录时必须按当前数据复查全部回调地址，授权码和 SAML 结果不能送到别人的地址。
func TestIdentityAuthorizeRechecksSavedCallbacksPostgres(t *testing.T) {
	onDomain := "https://" + callbackPlatformDomain + "/auth/identity-callback"
	onOrigin := callbackPlatformOrigin + "/auth/identity-callback"
	moveDomainToOtherTenant := func(t *testing.T, tx gdb.TX) error {
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, ""); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO public.tenant (id, name, domain) VALUES ($1, '回调归属测试', $2)", callbackOtherTenantID, callbackPlatformDomain)
		return err
	}
	cases := []struct {
		name     string
		redirect string
		acs      string // 非空时建 SAML 身份源，ACS 也是回调地址
		change   func(t *testing.T, tx gdb.TX) error
	}{
		{"tenant domain renamed", onDomain, "", func(t *testing.T, tx gdb.TX) error {
			return registerCallbackDomain(tx, consts.DefaultTenantId, "renamed.platform.example")
		}},
		{"tenant domain removed", onDomain, "", func(t *testing.T, tx gdb.TX) error {
			return registerCallbackDomain(tx, consts.DefaultTenantId, "")
		}},
		{"configured origin removed", onOrigin, "", func(t *testing.T, tx gdb.TX) error {
			useAllowedOrigins(t, "https://other-admin.platform.example")
			return nil
		}},
		{"domain moved to another tenant", onDomain, "", moveDomainToOtherTenant},
		{"configured origin host registered to another tenant", onOrigin, "", func(t *testing.T, tx gdb.TX) error {
			_, err := tx.Exec("INSERT INTO public.tenant (id, name, domain) VALUES ($1, '回调归属测试', 'admin.platform.example')", callbackOtherTenantID)
			return err
		}},
		// 返回页面仍是后台跨域白名单里的前端地址，只有 ACS 落在失效的域名上：每个回调地址都要复查。
		{"saml acs domain removed", onOrigin, "https://" + callbackPlatformDomain + directory.SAMLACSPath, func(t *testing.T, tx gdb.TX) error {
			return registerCallbackDomain(tx, consts.DefaultTenantId, "")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			useAllowedOrigins(t, callbackPlatformOrigin)
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				ctx = callbackLoginContext(ctx)
				if err := registerCallbackDomain(tx, consts.DefaultTenantId, callbackPlatformDomain); err != nil {
					return err
				}
				in := callbackOAuthLogin(c.name, c.redirect)
				if c.acs != "" {
					var err error
					if in, err = callbackSAMLLogin(c.name, c.redirect, c.acs); err != nil {
						return err
					}
				}
				id, err := IdentitySource().Save(ctx, in)
				if err != nil {
					return fmt.Errorf("callbacks owned by the tenant were rejected when saving: %w", err)
				}
				if err := c.change(t, tx); err != nil {
					return err
				}
				return authorizeRejectedByCallback(ctx, tx, id)
			})
		})
	}
}

// 回调地址仍属于租户时照常发起企业登录：OAuth 2.0 带上已保存的 redirect_uri，SAML 在本地签名请求，都写入一张登录票据。
func TestIdentityAuthorizeKeepsTrustedCallbacksPostgres(t *testing.T) {
	useAllowedOrigins(t, callbackPlatformOrigin)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = callbackLoginContext(ctx)
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, callbackPlatformDomain); err != nil {
			return err
		}
		redirect := "https://" + callbackPlatformDomain + "/auth/identity-callback"
		oauthID, err := IdentitySource().Save(ctx, callbackOAuthLogin("trusted oauth", redirect))
		if err != nil {
			return err
		}
		samlIn, err := callbackSAMLLogin("trusted saml", callbackPlatformOrigin+"/auth/identity-callback", "https://"+callbackPlatformDomain+directory.SAMLACSPath)
		if err != nil {
			return err
		}
		samlID, err := IdentitySource().Save(ctx, samlIn)
		if err != nil {
			return err
		}
		for _, id := range []int64{oauthID, samlID} {
			location, browser, err := IdentitySource().Authorize(ctx, id)
			if err != nil {
				return fmt.Errorf("source %d: login with callbacks still owned by the tenant failed: %w", id, err)
			}
			target, err := url.Parse(location)
			if err != nil || len(browser) != 64 {
				return fmt.Errorf("source %d: invalid authorization location %q or browser nonce: %v", id, location, err)
			}
			if id == oauthID && (!strings.HasPrefix(location, "https://id.example/authorize?") || target.Query().Get("redirect_uri") != redirect) {
				return fmt.Errorf("OAuth login did not use the saved redirect_uri: %s", location)
			}
			if id == samlID && (!strings.HasPrefix(location, "https://id.example/sso?") || target.Query().Get("SAMLRequest") == "") {
				return fmt.Errorf("SAML login did not build an AuthnRequest: %s", location)
			}
			n, err := dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: consts.DefaultTenantId, SourceId: id}).Count()
			if err != nil {
				return err
			}
			if n != 1 {
				return fmt.Errorf("source %d: expected one login ticket, got %d", id, n)
			}
		}
		return nil
	})
}

// SAML 断言回来后跳转到返回页面之前也要复查回调地址：回调已不属于租户时不暂存登录结果、不跳转；回调恢复可信后照常暂存并跳转。
func TestIdentitySAMLACSRechecksCallbacksBeforeRedirectPostgres(t *testing.T) {
	useAllowedOrigins(t, callbackPlatformOrigin)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = callbackLoginContext(ctx)
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, callbackPlatformDomain); err != nil {
			return err
		}
		redirect := "https://" + callbackPlatformDomain + "/auth/identity-callback"
		in, err := callbackSAMLLogin("acs recheck", redirect, callbackPlatformOrigin+directory.SAMLACSPath)
		if err != nil {
			return err
		}
		id, err := IdentitySource().Save(ctx, in)
		if err != nil {
			return err
		}
		source, err := sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		cfg, err := sourceConfig(ctx, source)
		if err != nil {
			return err
		}
		state, _ := identityNonce()
		browser, _ := identityNonce()
		ticket := entity.AdminIdentityTicket{Id: snowflake.GenID(), TenantId: source.TenantId, SourceId: id, SourceVersion: source.Version}
		if err := pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Data(do.AdminIdentityTicket{Id: ticket.Id, TenantId: ticket.TenantId, SourceId: id, SourceVersion: source.Version, StateHash: systemcredential.IdentityHash(state), BrowserHash: systemcredential.IdentityHash(browser), ExpiresAt: gtime.New(time.Now().Add(time.Minute))}).Insert()); err != nil {
			return err
		}
		result := identitySAMLResult{User: directory.User{ID: "acs-subject", Username: "acs-user", Active: true}, ValidUntil: time.Now().Add(time.Minute)}
		pending := func() (int, error) {
			return dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: ticket.TenantId, Id: ticket.Id}).Where("payload = '{}'::jsonb").Count()
		}
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, ""); err != nil {
			return err
		}
		if target, err := finishIdentitySAMLACS(ctx, source, cfg, ticket, result, state); !loginCallbackRejected(err) {
			return fmt.Errorf("SAML result was sent to a return page that no longer belongs to the tenant: target=%q err=%v", target, err)
		}
		if n, err := pending(); err != nil || n != 1 {
			return fmt.Errorf("a rejected redirect must leave the ticket unstaged: pending=%d err=%v", n, err)
		}
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, callbackPlatformDomain); err != nil {
			return err
		}
		target, err := finishIdentitySAMLACS(ctx, source, cfg, ticket, result, state)
		if err != nil {
			return fmt.Errorf("SAML result with callbacks owned by the tenant was rejected: %w", err)
		}
		if target != redirect+"?code=saml&state="+state {
			return fmt.Errorf("unexpected SAML return target %q", target)
		}
		if n, err := pending(); err != nil || n != 0 {
			return fmt.Errorf("the accepted SAML result was not staged: pending=%d err=%v", n, err)
		}
		return nil
	})
}

// 修复前回调地址只在发起登录和 SAML 跳转前复查：授权码、SAML 结果送出之后到前端兑换之前（OIDC 发现期间、票据 5 分钟有效期内），
// 域名可能已经被删除或转给别的租户，拿到授权码和票据的新域名持有人照样能兑换登录。兑换时必须再复查一次，
// 失效时拒绝并作废票据；回调仍可信时照常进入登录。
func TestIdentityCallbackRechecksCallbacksBeforeExchangePostgres(t *testing.T) {
	useAllowedOrigins(t, callbackPlatformOrigin)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		ctx = callbackLoginContext(ctx)
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, callbackPlatformDomain); err != nil {
			return err
		}
		redirect := "https://" + callbackPlatformDomain + "/auth/identity-callback"
		in, err := callbackSAMLLogin("exchange recheck", redirect, callbackPlatformOrigin+directory.SAMLACSPath)
		if err != nil {
			return err
		}
		id, err := IdentitySource().Save(ctx, in)
		if err != nil {
			return err
		}
		source, err := sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		cfg, err := sourceConfig(ctx, source)
		if err != nil {
			return err
		}
		stage := func() (state, browser string, ticketID int64, err error) {
			state, _ = identityNonce()
			browser, _ = identityNonce()
			ticket := entity.AdminIdentityTicket{Id: snowflake.GenID(), TenantId: source.TenantId, SourceId: id, SourceVersion: source.Version}
			if err := pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Data(do.AdminIdentityTicket{Id: ticket.Id, TenantId: ticket.TenantId, SourceId: id, SourceVersion: source.Version, StateHash: systemcredential.IdentityHash(state), BrowserHash: systemcredential.IdentityHash(browser), ExpiresAt: gtime.New(time.Now().Add(time.Minute))}).Insert()); err != nil {
				return "", "", 0, err
			}
			result := identitySAMLResult{User: directory.User{ID: "exchange-subject", Username: "exchange-user", Active: true}, ValidUntil: time.Now().Add(time.Minute)}
			_, err = finishIdentitySAMLACS(ctx, source, cfg, ticket, result, state)
			return state, browser, ticket.Id, err
		}
		state, browser, ticketID, err := stage()
		if err != nil {
			return fmt.Errorf("staging a SAML result with trusted callbacks failed: %w", err)
		}
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, ""); err != nil {
			return err
		}
		if out, err := IdentitySource().Callback(ctx, state, "saml", browser); !loginCallbackRejected(err) {
			return fmt.Errorf("a staged login was exchanged after its return page left the tenant: out=%v err=%v", out, err)
		}
		if n, err := dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: source.TenantId, Id: ticketID}).Count(); err != nil || n != 0 {
			return fmt.Errorf("the rejected ticket must be consumed: remaining=%d err=%v", n, err)
		}
		if err := registerCallbackDomain(tx, consts.DefaultTenantId, callbackPlatformDomain); err != nil {
			return err
		}
		state, browser, _, err = stage()
		if err != nil {
			return err
		}
		if _, err := IdentitySource().Callback(ctx, state, "saml", browser); loginCallbackRejected(err) {
			return fmt.Errorf("a login whose callbacks still belong to the tenant was rejected: %w", err)
		}
		return nil
	})
}
