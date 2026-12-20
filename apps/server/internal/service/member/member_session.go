package member

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/memberoauth"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/library/token"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/viewtime"
)

type memberSessionSource struct {
	PasswordRequest int64  `json:"request,omitempty"`
	LoginTime       string `json:"loginTime,omitempty"`
	IP              string `json:"ip,omitempty"`
	UserAgent       string `json:"userAgent,omitempty"`
	Version         int    `json:"v"`
	SessionID       string `json:"sid"`
	Method          string `json:"method"`
	IdentityID      int64  `json:"identity"`
	ProviderID      int64  `json:"provider"`
	IdentityVersion int64  `json:"identityVersion"`
	SourceVersion   int64  `json:"sourceVersion"`
	AppVersion      int64  `json:"appVersion"`
	Scene           string `json:"scene"`
}

func decodeMemberSession(raw, sid string) (memberSessionSource, bool) {
	var source memberSessionSource
	if raw == "" || sid == "" {
		return source, false
	}
	if json.Unmarshal([]byte(raw), &source) != nil || source.Version != 1 || !memberoauth.Equal(source.SessionID, sid) {
		return source, false
	}
	if source.Method == "password" {
		return source, source.IdentityID == 0 && source.ProviderID == 0
	}
	return source, (source.Method == "social" || source.Method == "sms") && source.IdentityID > 0 && source.IdentityVersion > 0 && source.SourceVersion > 0
}

func saveMemberSourceSession(ctx context.Context, tenant string, member int64, sid string, ttl int, source memberSessionSource) error {
	if tenant == "" || member <= 0 || sid == "" || ttl <= 0 {
		return memberSessionExpiredError()
	}
	source.LoginTime = viewtime.Format(gtime.Now())
	source.IP = bizctx.ClientIP(ctx)
	source.UserAgent = bizctx.UserAgent(ctx)
	source.Version = 1
	source.SessionID = sid
	raw, err := json.Marshal(source)
	if err != nil {
		return err
	}
	if _, ok := decodeMemberSession(string(raw), sid); !ok {
		return memberSessionExpiredError()
	}
	_, err = g.Redis().Do(ctx, "EVAL", `
 redis.call('SETEX',KEYS[1],ARGV[1],ARGV[2])
 redis.call('ZREMRANGEBYSCORE',KEYS[2],'-inf',ARGV[3])
 redis.call('ZADD',KEYS[2],ARGV[3]+ARGV[1],ARGV[4])
 local last=redis.call('ZRANGE',KEYS[2],-1,-1,'WITHSCORES')
 redis.call('EXPIREAT',KEYS[2],last[2])
 return 1`, 2, membersessions.Key(tenant, member, sid), membersessions.DeviceIndex(tenant, member), ttl, string(raw), time.Now().Unix(), sid)
	return err
}

func readPortalMemberSession(ctx context.Context, tenantId string, memberId int64, sessionId string) (memberSessionSource, bool) {
	value, err := g.Redis().Get(ctx, membersessions.Key(tenantId, memberId, sessionId))
	if err != nil {
		// GoFrame 的外层错误包含完整 Redis 命令和会话 ID，只记录底层原因。
		g.Log().Warningf(ctx, "读取会员会话失败 error=%s", safelog.DiagnosticError(gerror.Cause(err)))
		return memberSessionSource{}, false
	}
	return decodeMemberSession(value.String(), sessionId)
}

func (s *MemberService) matchPortalMemberSession(ctx context.Context, tenantId string, memberId int64, sessionId string, version int64) bool {
	if tenantId == "" || memberId <= 0 || sessionId == "" {
		return false
	}
	if checked, ok := ctx.Value(portalSessionKey{}).(checkedPortalSession); ok && checked.tenant == tenantId && checked.member == memberId && checked.sid == sessionId && checked.version == version {
		return true
	}
	source, ok := readPortalMemberSession(ctx, tenantId, memberId, sessionId)
	if !ok {
		return false
	}
	// 会员路由不经过后台的租户中间件：每次请求都复查租户，停用或到期后已登录的会员立即失效。
	usable, err := memberTenantUsableIn(pgmodel.Public(ctx, dao.Tenant), tenantId)
	if err != nil {
		g.Log().Warningf(ctx, "读取会员所属租户失败 error=%s", safelog.DiagnosticError(err))
		return false
	}
	if !usable {
		return false
	}
	if source.Method == "password" {
		return true
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return validateMemberSourceTx(ctx, tx, tenantId, memberId, source)
	})
	return err == nil
}

func validateMemberSourceTx(ctx context.Context, tx gdb.TX, tenant string, member int64, source memberSessionSource) error {
	if source.Method == "sms" {
		var identity entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, Id: source.IdentityID, MemberId: member, Status: "active", SecurityVersion: source.IdentityVersion}).Fields("id").Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		cfg, err := memberSMSConfigTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		if identity.Id == 0 || !cfg.Enabled || cfg.SecurityVersion != source.SourceVersion {
			return memberSessionExpiredError()
		}
		return nil
	}
	if source.Method != "social" || source.ProviderID <= 0 {
		return memberSessionExpiredError()
	}
	var identity entity.TenantMemberIdentity
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Id: source.IdentityID, MemberId: member, Status: "active", SecurityVersion: source.IdentityVersion}).Fields("id,provider,identity_namespace,upstream_grant_id").Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	p, err := memberProviderTx(ctx, tx, tenant, source.ProviderID, true, false)
	if err != nil {
		return memberSessionExpiredError()
	}
	if identity.Id == 0 || identity.Provider != p.Row.Provider || identity.IdentityNamespace != p.Row.IdentityNamespace || p.Row.SecurityVersion != source.SourceVersion || p.App.SecurityVersion != source.AppVersion {
		return memberSessionExpiredError()
	}
	if identity.UpstreamGrantId > 0 {
		var grant entity.PlatformMemberOauthGrant
		if err := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: identity.UpstreamGrantId, Status: "active"}).Fields("id").Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if grant.Id == 0 {
			return memberSessionExpiredError()
		}
	}
	return nil
}

// issueMemberSession 发放会员会话；restored 表示这次登录恢复了本人注销的账号，会员端据此提示。
// 登录流程不直接调用它，而是经 beginMemberLogin（先判断二次验证）和 finishMemberLogin（记录登录）。
func issueMemberSession(ctx context.Context, tenant string, member entity.TenantMember, version int64, source memberSessionSource, restored bool) (*model.MemberAuthResult, error) {
	snapshot, err := memberSessionPolicy(ctx, tenant, member.Id)
	if err != nil {
		return nil, err
	}
	source.PasswordRequest = snapshot
	sid, err := memberoauth.Random()
	if err != nil {
		return nil, memberAuthError("member_auth.member_auth_unavailable")
	}
	maxAge := memberAccessTokenMaxAgeSeconds(ctx, tenant)
	accessToken, err := token.GenerateMemberAccessTokenWithSessionVersion(ctx, member.Id, tenant, member.Username, sid, version, maxAge)
	if err != nil {
		return nil, err
	}
	if err = saveMemberSourceSession(ctx, tenant, member.Id, sid, maxAge, source); err != nil {
		return nil, memberAuthError("member_auth.member_auth_unavailable")
	}
	return &model.MemberAuthResult{Status: "authenticated", AccessToken: accessToken, TenantID: tenant, MemberID: member.Id, Username: member.Username, Nickname: member.Nickname, Restored: restored}, nil
}

func (s *MemberAuthService) Logout(ctx context.Context, auth model.MemberPortalAuthenticatedInput) error {
	if !s.memberSvc.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return memberSessionExpiredError()
	}
	if err := tenancy.Service().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := validatePortalMemberTx(ctx, tx, auth, false)
		return err
	}); err != nil {
		return err
	}
	return membersessions.Remove(ctx, auth.TenantId, auth.MemberId, auth.SessionId)
}

// memberAccessTokenMaxAgeSeconds 返回会员登录令牌和服务端会话共用的有效期，来自租户的系统参数。
func memberAccessTokenMaxAgeSeconds(ctx context.Context, tenantId string) int {
	return configSvc.RuntimeIntForTenant(ctx, tenantId, systemconfig.MemberAccessTokenExpireMinutesKey, 120) * 60
}
