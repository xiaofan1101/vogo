package member

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/snowflake"
)

const memberFlowFields = "created_at,id,tenant_id,provider_id,config_version,platform_app_version,state_hash,browser_hash,completion_challenge,entry_hash,result_hash,purpose,scene,member_id,session_version,session_hash,qr_session_id,origin,return_path,status,private_cipher,expires_at,result_expires_at"

type memberFlowPrivate struct {
	Action   string               `json:"action"`
	State    string               `json:"state"`
	Nonce    string               `json:"nonce"`
	PKCE     string               `json:"pkce"`
	Code     string               `json:"code,omitempty"`
	Identity memberoauth.Identity `json:"identity"`
}
type memberFlowLocator struct {
	Tenant string `json:"tenant"`
	ID     int64  `json:"id"`
	Proof  string `json:"proof"`
}

func memberRouteKey(kind, proof string) string {
	return "vogo:member:route:" + kind + ":" + memberoauth.Hash(proof)
}

// memberRouteMAC 是 Redis 里授权路由定位信息的校验值：绑定路由种类、浏览器证明、租户和记录编号。
func memberRouteMAC(ctx context.Context, kind, proof, tenant string, id int64) (string, error) {
	return memberMAC(ctx, memberRoutePurpose, kind, proof, tenant, strconv.FormatInt(id, 10))
}
func memberPutRoute(ctx context.Context, kind, proof, tenant string, id int64, ttl int) error {
	routeMAC, err := memberRouteMAC(ctx, kind, proof, tenant, id)
	if err != nil {
		return err
	}
	locator := memberFlowLocator{Tenant: tenant, ID: id, Proof: routeMAC}
	raw, err := json.Marshal(locator)
	if err != nil {
		return err
	}
	if err = g.Redis().SetEX(ctx, memberRouteKey(kind, proof), string(raw), int64(ttl)); err != nil {
		return memberAuthError("member_auth.member_auth_unavailable")
	}
	return nil
}
func memberGetRoute(ctx context.Context, kind, proof string) (memberFlowLocator, error) {
	var out memberFlowLocator
	if !memberoauth.ValidChallenge(proof) {
		return out, memberAuthError("member_auth.authorization_expired")
	}
	value, err := g.Redis().Get(ctx, memberRouteKey(kind, proof))
	if err != nil {
		return out, memberAuthError("member_auth.member_auth_unavailable")
	}
	if json.Unmarshal([]byte(value.String()), &out) != nil || out.Tenant == "" || out.ID <= 0 {
		return out, memberAuthError("member_auth.authorization_expired")
	}
	routeMAC, err := memberRouteMAC(ctx, kind, proof, out.Tenant, out.ID)
	if err != nil {
		return out, err
	}
	if !memberoauth.Equal(out.Proof, routeMAC) {
		return out, memberAuthError("member_auth.authorization_expired")
	}
	return out, nil
}

// memberAuthIPRate 按请求来源计数：来源取 clientip.Bucket，IPv6 同一 /64 内的地址算作一个来源，
// 与后台登录和全局限流一致，换地址拿不到新额度。按来源计数一律走这里，不把原始地址交给 memberAuthRate。
func memberAuthIPRate(ctx context.Context, tenant, kind string, limit, seconds int) error {
	return memberAuthRate(ctx, tenant, kind, clientip.Bucket(bizctx.ClientIP(ctx)), limit, seconds)
}

// memberAuthRate 在 seconds 秒的窗口内对 identity 计数，超过 limit 时拒绝；按来源计数用 memberAuthIPRate。
func memberAuthRate(ctx context.Context, tenant, kind, identity string, limit, seconds int) error {
	key := "vogo:member:rate:" + memberoauth.Hash(tenant+"\x00"+kind+"\x00"+identity)
	value, err := g.Redis().Do(ctx, "EVAL", `local n=redis.call('INCR',KEYS[1]);if n==1 then redis.call('EXPIRE',KEYS[1],ARGV[1]) end;return n`, 1, key, seconds)
	if err != nil {
		return memberAuthError("member_auth.member_auth_unavailable")
	}
	if value.Int() > limit {
		return memberAuthError("member_auth.auth_rate_limited")
	}
	return nil
}
func memberFlowTx(ctx context.Context, tx gdb.TX, tenant string, id int64, lock bool) (entity.TenantMemberOauthFlow, error) {
	var f entity.TenantMemberOauthFlow
	q := dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: tenant, Id: id}).Fields(memberFlowFields)
	if lock {
		q = q.LockUpdate()
	}
	if err := q.Scan(&f); err != nil && !pgmodel.IsNoRows(err) {
		return f, err
	}
	if f.Id == 0 || f.ExpiresAt == nil || !f.ExpiresAt.After(gtime.Now()) {
		return f, memberAuthError("member_auth.authorization_expired")
	}
	return f, nil
}
func memberCheckFlowProvider(f entity.TenantMemberOauthFlow, p memberResolvedProvider) error {
	if f.ProviderId != p.Row.Id || f.ConfigVersion != p.Row.Version || f.PlatformAppVersion != p.App.Version {
		return memberAuthError("member_auth.config_changed")
	}
	return nil
}

func (s *MemberAuthService) Start(ctx context.Context, in model.MemberAuthStartInput) (*model.MemberAuthStartOutput, error) {
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return nil, err
	}
	if err = memberValidateOrigin(ctx, in.Origin, tenant); err != nil {
		return nil, err
	}
	if !memberoauth.ValidChallenge(in.Challenge) || (in.Purpose != "login" && in.Purpose != "bind" && in.Purpose != "reauth" && in.Purpose != "test") {
		return nil, memberAuthError("member_auth.invalid_auth_request")
	}
	if err = memberAuthIPRate(ctx, tenant, "oauth-start", 30, 60); err != nil {
		return nil, err
	}
	if in.Purpose == "bind" || in.Purpose == "reauth" {
		if in.Auth.TenantId != tenant || !s.memberSvc.matchPortalMemberSession(ctx, tenant, in.Auth.MemberId, in.Auth.SessionId, in.Auth.SessionVersion) {
			return nil, memberSessionExpiredError()
		}
	}
	if in.Purpose == "test" {
		return nil, memberAuthError("member_auth.invalid_auth_request")
	}
	return s.startFlow(ctx, tenant, in)
}
func (s *MemberAuthService) startFlow(ctx context.Context, tenant string, in model.MemberAuthStartInput) (*model.MemberAuthStartOutput, error) {
	id := snowflake.GenID()
	entry, err := memberoauth.Random()
	if err != nil {
		return nil, err
	}
	state, err := memberoauth.Random()
	if err != nil {
		return nil, err
	}
	nonce, err := memberoauth.Random()
	if err != nil {
		return nil, err
	}
	pkce, err := memberoauth.Random()
	if err != nil {
		return nil, err
	}
	origin, err := memberLoginOrigin(ctx)
	if err != nil {
		return nil, err
	}
	private, err := memberSeal(ctx, tenant, id, "flow", memberFlowPrivate{Action: in.Action, State: state, Nonce: nonce, PKCE: pkce})
	if err != nil {
		return nil, err
	}
	err = withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		p, err := memberProviderTx(ctx, tx, tenant, in.ProviderID, true, true)
		if err != nil {
			return err
		}
		if !memberoauth.Supports(p.Row.Provider, in.Scene) {
			return memberAuthError("member_auth.scenario_unsupported")
		}
		if in.Purpose == "bind" || in.Purpose == "reauth" {
			if _, err := validatePortalMemberTx(ctx, tx, in.Auth, true); err != nil {
				return err
			}
		}
		expires := memberSafeExpiry(time.Now(), 300)
		if in.QRSessionID > 0 {
			qr, err := memberQRTx(ctx, tx, tenant, in.QRSessionID, true)
			if err != nil {
				return err
			}
			if qr.Status != "pending" || qr.ProviderId != p.Row.Id {
				return memberAuthError("member_auth.qr_expired")
			}
			expires = qr.ExpiresAt
		}
		return pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Data(do.TenantMemberOauthFlow{Id: id, TenantId: tenant, ProviderId: p.Row.Id, ConfigVersion: p.Row.Version, PlatformAppVersion: p.App.Version, StateHash: memberoauth.Hash(state), CompletionChallenge: in.Challenge, EntryHash: memberoauth.Hash(entry), Purpose: in.Purpose, Scene: in.Scene, MemberId: in.Auth.MemberId, SessionVersion: in.Auth.SessionVersion, SessionHash: memberoauth.Hash(in.Auth.SessionId), QrSessionId: in.QRSessionID, Origin: in.Origin, Status: "created", PrivateCipher: private, ExpiresAt: expires}).Insert())
	})
	if err != nil {
		return nil, err
	}
	if err = memberPutRoute(ctx, "entry", entry, tenant, id, 300); err != nil {
		return nil, err
	}
	if err = memberPutRoute(ctx, "state", state, tenant, id, 300); err != nil {
		return nil, err
	}
	return &model.MemberAuthStartOutput{FlowID: id, EntryURL: origin + "/api/v1/member/oauth/entry?ticket=" + url.QueryEscape(entry), ExpiresIn: 300}, nil
}

// Entry runs on the central login origin. The cookie is created there, never on the tenant's behalf.
func (s *MemberAuthService) Entry(ctx context.Context, ticket, browser string) (string, string, error) {
	loc, err := memberGetRoute(ctx, "entry", ticket)
	if err != nil {
		return "", "", err
	}
	if !memberoauth.ValidChallenge(browser) {
		browser, err = memberoauth.Random()
		if err != nil {
			return "", "", err
		}
	}
	var location string
	err = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		f, err := memberFlowTx(ctx, tx, loc.Tenant, loc.ID, true)
		if err != nil {
			return err
		}
		if f.Status != "created" || !memberoauth.Equal(f.EntryHash, memberoauth.Hash(ticket)) {
			return memberAuthError("member_auth.authorization_expired")
		}
		p, err := memberProviderTx(ctx, tx, loc.Tenant, f.ProviderId, true, true)
		if err != nil {
			return err
		}
		if err = memberCheckFlowProvider(f, p); err != nil {
			return err
		}
		var private memberFlowPrivate
		if err = memberOpen(ctx, loc.Tenant, f.Id, "flow", f.PrivateCipher, &private); err != nil {
			return err
		}
		if p.Row.Provider == "alipay" && f.Scene == "in_app" {
			location = p.Config.CallbackURL + "?entry=" + url.QueryEscape(ticket)
		} else {
			location, err = p.Config.AuthorizationURL(private.State, private.Nonce, memberoauth.Hash(private.PKCE), f.Scene)
			if err != nil {
				return err
			}
		}
		return pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: loc.Tenant, Id: f.Id, Status: "created"}).Data(do.TenantMemberOauthFlow{Status: "started", BrowserHash: memberoauth.Hash(browser)}).Update())
	})
	return location, browser, err
}

// Apple POST receipts cannot use a Lax cookie. Resume consumes the receipt only after a top-level GET restores it.
func (s *MemberAuthService) AppleReceive(ctx context.Context, state, code string, appID int64) (string, error) {
	loc, err := memberGetRoute(ctx, "state", state)
	if err != nil {
		return "", err
	}
	if code == "" || len(code) > 8192 {
		return "", memberAuthError("member_auth.authorization_failed")
	}
	resume, err := memberoauth.Random()
	if err != nil {
		return "", err
	}
	err = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		f, err := memberFlowTx(ctx, tx, loc.Tenant, loc.ID, true)
		if err != nil {
			return err
		}
		if f.Status != "started" || !memberoauth.Equal(f.StateHash, memberoauth.Hash(state)) {
			return memberAuthError("member_auth.authorization_expired")
		}
		p, err := memberProviderTx(ctx, tx, loc.Tenant, f.ProviderId, true, true)
		if err != nil {
			return err
		}
		if p.Row.Provider != "apple" || memberAppRef(p) != appID {
			return memberAuthError("member_auth.authorization_failed")
		}
		if err = memberCheckFlowProvider(f, p); err != nil {
			return err
		}
		var private memberFlowPrivate
		if err = memberOpen(ctx, loc.Tenant, f.Id, "flow", f.PrivateCipher, &private); err != nil {
			return err
		}
		private.Code = code
		sealed, err := memberSeal(ctx, loc.Tenant, f.Id, "flow", private)
		if err != nil {
			return err
		}
		return pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: loc.Tenant, Id: f.Id, Status: "started"}).Data(do.TenantMemberOauthFlow{Status: "callback_received", PrivateCipher: sealed, ResultHash: memberoauth.Hash(resume)}).Update())
	})
	if err != nil {
		return "", err
	}
	if err = memberPutRoute(ctx, "resume", resume, loc.Tenant, loc.ID, 300); err != nil {
		return "", err
	}
	origin, err := memberLoginOrigin(ctx)
	return origin + "/api/v1/member/oauth/resume?ticket=" + url.QueryEscape(resume), err
}
func memberAppRef(p memberResolvedProvider) int64 {
	if p.App.Id > 0 {
		return p.App.Id
	}
	return p.Row.Id
}

func (s *MemberAuthService) Callback(ctx context.Context, provider string, appID int64, state, code, browser string) (string, error) {
	loc, err := memberGetRoute(ctx, "state", state)
	if err != nil {
		return "", err
	}
	return s.exchangeFlow(ctx, loc, provider, appID, "started", state, code, browser)
}
func (s *MemberAuthService) Resume(ctx context.Context, ticket, browser string) (string, error) {
	loc, err := memberGetRoute(ctx, "resume", ticket)
	if err != nil {
		return "", err
	}
	return s.exchangeFlow(ctx, loc, "apple", 0, "callback_received", ticket, "", browser)
}
func (s *MemberAuthService) exchangeFlow(ctx context.Context, loc memberFlowLocator, provider string, appID int64, expected, proof, code, browser string) (string, error) {
	if !memberoauth.ValidChallenge(browser) {
		return "", memberAuthError("member_auth.browser_mismatch")
	}
	var f entity.TenantMemberOauthFlow
	var p memberResolvedProvider
	var private memberFlowPrivate
	err := withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		var err error
		f, err = memberFlowTx(ctx, tx, loc.Tenant, loc.ID, true)
		if err != nil {
			return err
		}
		if f.Status != expected || !memberoauth.Equal(f.BrowserHash, memberoauth.Hash(browser)) {
			return memberAuthError("member_auth.authorization_expired")
		}
		stored := f.StateHash
		if expected == "callback_received" {
			stored = f.ResultHash
		}
		if !memberoauth.Equal(stored, memberoauth.Hash(proof)) {
			return memberAuthError("member_auth.authorization_expired")
		}
		p, err = memberProviderTx(ctx, tx, loc.Tenant, f.ProviderId, true, true)
		if err != nil {
			return err
		}
		if p.Row.Provider != provider || (appID > 0 && memberAppRef(p) != appID) {
			return memberAuthError("member_auth.authorization_failed")
		}
		if err = memberCheckFlowProvider(f, p); err != nil {
			return err
		}
		if err = memberOpen(ctx, loc.Tenant, f.Id, "flow", f.PrivateCipher, &private); err != nil {
			return err
		}
		if expected == "callback_received" {
			code = private.Code
		}
		if code == "" || len(code) > 8192 {
			return memberAuthError("member_auth.authorization_failed")
		}
		return pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: loc.Tenant, Id: f.Id, Status: expected}).Data(do.TenantMemberOauthFlow{Status: "exchanging", ResultHash: "", PrivateCipher: ""}).Update())
	})
	if err != nil {
		return "", err
	}
	identity, err := memberoauth.NewClient().Exchange(ctx, p.Config, code, private.PKCE, private.Nonce)
	if err != nil {
		_ = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
			if err := memberCheckEventWatermarkTx(ctx, tx, f, p.Config, identity.Subject); err != nil {
				return err
			}
			return pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: loc.Tenant, Id: f.Id, Status: "exchanging"}).Data(do.TenantMemberOauthFlow{Status: "failed", PrivateCipher: ""}).Update())
		})
		return "", memberAuthError("member_auth.authorization_failed")
	}
	result, err := memberoauth.Random()
	if err != nil {
		return "", err
	}
	private = memberFlowPrivate{Action: private.Action, Identity: identity}
	sealed, err := memberSeal(ctx, loc.Tenant, f.Id, "flow", private)
	if err != nil {
		return "", err
	}
	err = withMemberAuthTenant(ctx, loc.Tenant, func(ctx context.Context, tx gdb.TX) error {
		current, err := memberProviderTx(ctx, tx, loc.Tenant, f.ProviderId, true, true)
		if err != nil {
			return err
		}
		if err = memberCheckFlowProvider(f, current); err != nil {
			return err
		}
		if err := memberCheckEventWatermarkTx(ctx, tx, f, p.Config, identity.Subject); err != nil {
			return err
		}
		return pgmodel.RequireOne(dao.TenantMemberOauthFlow.Ctx(ctx).TX(tx).Where(do.TenantMemberOauthFlow{TenantId: loc.Tenant, Id: f.Id, Status: "exchanging"}).WhereGT("expires_at", gtime.Now()).Data(do.TenantMemberOauthFlow{Status: "verified", PrivateCipher: sealed, ResultHash: memberoauth.Hash(result), ResultExpiresAt: memberSafeExpiry(time.Now(), 60)}).Update())
	})
	if err != nil {
		return "", err
	}
	if err = memberPutRoute(ctx, "result", result, loc.Tenant, f.Id, 60); err != nil {
		return "", err
	}
	if f.QrSessionId > 0 {
		origin, err := memberLoginOrigin(ctx)
		return origin + "/api/v1/member/qr/confirm?ticket=" + url.QueryEscape(result), err
	}
	return f.Origin + f.ReturnPath + "?ticket=" + url.QueryEscape(result) + "&flow=" + strconv.FormatInt(f.Id, 10), nil
}

func memberAuthAuditTx(ctx context.Context, tx gdb.TX, tenant string, member, identity int64, provider, action, code string) error {
	return pgmodel.RequireOne(dao.TenantMemberIdentityEvent.Ctx(ctx).TX(tx).Data(do.TenantMemberIdentityEvent{Id: snowflake.GenID(), TenantId: tenant, MemberId: member, IdentityId: identity, Provider: provider, Action: action, ResultCode: code, TraceId: bizctx.TraceID(ctx)}).Insert())
}
