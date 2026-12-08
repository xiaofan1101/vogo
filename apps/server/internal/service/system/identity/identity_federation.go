package identity

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/directory"
	"vogo/internal/library/envelope"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemcredential "vogo/internal/service/system/credential"
)

const identitySAMLPurpose = "identity_ticket.saml"

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.admin_identity_ticket", Column: "payload", JSON: true})
}

type identitySAMLResult struct {
	User       directory.User `json:"user"`
	ValidUntil time.Time      `json:"validUntil"`
}

// Same stable subject under a different authority must never take over an existing binding.
func federationAuthorityChanged(old, next directory.Config) bool {
	if !old.LoginOnly() {
		return false
	}
	if old.Federation == nil || next.Federation == nil {
		return true
	}
	a, b := old.Federation, next.Federation
	return a.AuthorizationURL != b.AuthorizationURL || a.TokenURL != b.TokenURL || a.UserInfoURL != b.UserInfoURL || a.JWKSURL != b.JWKSURL || a.Fields.Subject != b.Fields.Subject || a.SAML.SSOURL != b.SAML.SSOURL || a.SAML.NameIDFormat != b.SAML.NameIDFormat
}

// samlSigningCertChanged 判断 SAML IdP 签名证书是否被更换。
func samlSigningCertChanged(old, next directory.Config) bool {
	if next.Kind != "saml" || old.Federation == nil || next.Federation == nil {
		return false
	}
	return strings.TrimSpace(old.Federation.SAML.IDPCert) != strings.TrimSpace(next.Federation.SAML.IDPCert)
}

func (s *sIdentitySource) Metadata(ctx context.Context, id int64) (string, error) {
	if err := identityPermission(ctx, "list"); err != nil {
		return "", err
	}
	var cfg directory.Config
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		source, err := sourceTx(ctx, tx, id, false)
		if err != nil {
			return err
		}
		cfg, err = sourceConfig(ctx, source)
		return err
	})
	if err != nil {
		return "", err
	}
	return directory.SAMLMetadata(cfg)
}

// ACS accepts the IdP's cross-site form, but does not create a login session.
// The validated identity is sealed to a pending ticket; its browser cookie must
// subsequently be presented on our same-origin callback endpoint.
func (s *sIdentitySource) SAMLACS(ctx context.Context, state, response string) (string, error) {
	if len(state) != 64 || len(response) == 0 || len(response) > directory.MaxSAMLResponse {
		return "", directory.ErrCredentials
	}
	ctx, err := identityPublicContext(ctx)
	if err != nil {
		return "", directory.ErrCredentials
	}
	var ticket entity.AdminIdentityTicket
	var source entity.AdminIdentitySource
	var cfg directory.Config
	err = tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := identityOptional(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{TenantId: bizctx.TenantID(ctx), StateHash: systemcredential.IdentityHash(state)}).WhereGT("expires_at", gtime.Now()).Where("payload = '{}'::jsonb").Fields("id,tenant_id,source_id,source_version").Scan(&ticket)); err != nil {
			return err
		}
		if ticket.Id == 0 {
			return directory.ErrCredentials
		}
		var err error
		source, err = sourceTx(ctx, tx, ticket.SourceId, false)
		if err != nil {
			return err
		}
		if source.Status != 1 || source.Kind != "saml" || source.Version != ticket.SourceVersion {
			return directory.ErrCredentials
		}
		cfg, err = sourceConfig(ctx, source)
		return err
	})
	if err != nil {
		return "", directory.ErrCredentials
	}
	if err = identityRedirectRate(ctx); err != nil {
		return "", err
	}
	user, validUntil, err := directory.VerifySAML(cfg, response, state)
	if err != nil {
		return "", directory.ErrCredentials
	}
	return finishIdentitySAMLACS(ctx, source, cfg, ticket, identitySAMLResult{User: user, ValidUntil: validUntil}, state)
}

// finishIdentitySAMLACS 断言验证通过后，把结果暂存到待处理票据，返回带一次性 state 的登录回调页地址。
// 暂存之前先复查已保存的回调地址仍属于租户（与保存、发起登录同一校验）：失效时不暂存、不跳转，返回配置错误。
func finishIdentitySAMLACS(ctx context.Context, source entity.AdminIdentitySource, cfg directory.Config, ticket entity.AdminIdentityTicket, result identitySAMLResult, state string) (string, error) {
	if err := identitySourceCallbacksTrusted(ctx, source.TenantId, source.Id, cfg); err != nil {
		return "", err
	}
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		return stageIdentitySAMLTx(ctx, tx, source, ticket, result.User, result.ValidUntil)
	})
	if err != nil {
		return "", directory.ErrCredentials
	}
	target, err := url.Parse(cfg.RedirectURL)
	if err != nil {
		return "", directory.ErrCredentials
	}
	target.RawQuery = url.Values{"code": {"saml"}, "state": {state}}.Encode()
	return target.String(), nil
}

func stageIdentitySAMLTx(ctx context.Context, tx gdb.TX, source entity.AdminIdentitySource, ticket entity.AdminIdentityTicket, user directory.User, validUntil time.Time) error {
	if ticket.Id <= 0 || ticket.TenantId != bizctx.TenantID(ctx) || ticket.TenantId != source.TenantId || ticket.SourceId != source.Id || !validUntil.After(time.Now()) || user.Validate() != nil || !user.Active {
		return directory.ErrCredentials
	}
	current, err := sourceTx(ctx, tx, source.Id, true)
	if err != nil {
		return err
	}
	if current.Status != 1 || current.Kind != "saml" || current.Version != ticket.SourceVersion || current.Version != source.Version {
		return directory.ErrCredentials
	}
	payload, err := identityJSON(ctx, ticket.TenantId, ticket.Id, identitySAMLPurpose, identitySAMLResult{User: user, ValidUntil: validUntil})
	if err != nil {
		return err
	}
	return pgmodel.RequireOne(dao.AdminIdentityTicket.Ctx(ctx).TX(tx).Where(do.AdminIdentityTicket{Id: ticket.Id, TenantId: ticket.TenantId, SourceId: source.Id, SourceVersion: source.Version}).WhereGT("expires_at", gtime.Now()).Where("payload = '{}'::jsonb").Data(do.AdminIdentityTicket{Payload: payload}).Update())
}

func identitySAMLUser(ctx context.Context, ticket entity.AdminIdentityTicket) (directory.User, error) {
	if ticket.Payload == nil {
		return directory.User{}, directory.ErrCredentials
	}
	raw, err := envelope.DecryptJSONObject(ctx, ticket.TenantId, ticket.Id, identitySAMLPurpose, ticket.Payload.Map())
	if err != nil {
		return directory.User{}, directory.ErrCredentials
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return directory.User{}, directory.ErrCredentials
	}
	var result identitySAMLResult
	if json.Unmarshal(data, &result) != nil || !result.ValidUntil.After(time.Now()) || result.User.Validate() != nil || !result.User.Active {
		return directory.User{}, directory.ErrCredentials
	}
	return result.User, nil
}
