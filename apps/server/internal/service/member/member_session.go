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
	PasswordRequest int64      `json:"request,omitempty"`
	LoginTime       string     `json:"loginTime,omitempty"`
	IP              string     `json:"ip,omitempty"`
	UserAgent       string     `json:"userAgent,omitempty"`
	Version         int        `json:"v"`
	SessionID       string     `json:"sid"`
	Method          string     `json:"method"`
	IdentityID      int64      `json:"identity"`
	ProviderID      int64      `json:"provider"`
	IdentityVersion int64      `json:"identityVersion"`
	SourceVersion   int64      `json:"sourceVersion"`
	AppVersion      int64      `json:"appVersion"`
	Scene           string     `json:"scene"`
	AuthorizedAt    *time.Time `json:"authorizedAt,omitempty"`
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
	return source, ((source.Method == "social" && source.AuthorizedAt != nil) || source.Method == "sms") && source.IdentityID > 0 && source.IdentityVersion > 0 && source.SourceVersion > 0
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
 redis.call('ZREMRANGEBYSCORE',KEYS[2],'-inf',ARGV[3])
 redis.call('ZADD',KEYS[2],ARGV[3]+ARGV[1],ARGV[4])
 local last=redis.call('ZRANGE',KEYS[2],-1,-1,'WITHSCORES')
 redis.call('EXPIREAT',KEYS[2],last[2])
 redis.call('SETEX',KEYS[1],ARGV[1],ARGV[2])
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
	err = tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return validateMemberSourceTx(ctx, tx, tenantId, memberId, source)
	})
	return err == nil
}

func validateMemberSourceTx(ctx context.Context, tx gdb.TX, tenant string, member int64, source memberSessionSource) error {
	_, err := memberSourceProviderTx(ctx, tx, tenant, member, source, false)
	return err
}

type memberSourceCheck struct {
	provider       string
	updateIdentity bool
}

// memberSourceProviderTx 复查登录手机号或第三方绑定及配置版本，返回当前身份对应的审计来源。
// 登录收尾要把公共应用的共享锁持有到事务结束，已登录请求只读当前状态。
func memberSourceProviderTx(ctx context.Context, tx gdb.TX, tenant string, member int64, source memberSessionSource, login bool) (memberSourceCheck, error) {
	var checked memberSourceCheck
	if source.Method == "sms" {
		var identity entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, Id: source.IdentityID, MemberId: member, Status: "active", SecurityVersion: source.IdentityVersion}).WhereNull("released_at").Fields("id").Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
			return checked, err
		}
		cfg, err := memberSMSConfigTx(ctx, tx, tenant)
		if err != nil {
			return checked, err
		}
		if identity.Id == 0 || !cfg.Enabled || cfg.SecurityVersion != source.SourceVersion {
			return checked, memberSessionExpiredError()
		}
		checked.provider = "sms"
		return checked, nil
	}
	if source.Method != "social" || source.ProviderID <= 0 || source.AuthorizedAt == nil || source.AuthorizedAt.IsZero() {
		return checked, memberSessionExpiredError()
	}
	var identity entity.TenantMemberIdentity
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Id: source.IdentityID, MemberId: member, Status: "active", SecurityVersion: source.IdentityVersion}).WhereNull("released_at").Fields("id,provider,identity_namespace,upstream_grant_id,subject,last_authenticated_at").Scan(&identity); err != nil && !pgmodel.IsNoRows(err) {
		return checked, err
	}
	var lockRows func(*gdb.Model) *gdb.Model
	if login {
		lockRows = (*gdb.Model).LockShared
	}
	p, err := memberReadProviderTx(ctx, tx, tenant, source.ProviderID, true, lockRows)
	if err != nil {
		return checked, memberSessionExpiredError()
	}
	if identity.Id == 0 || identity.Provider != p.Row.Provider || identity.IdentityNamespace != p.Row.IdentityNamespace || p.Row.SecurityVersion != source.SourceVersion || p.App.SecurityVersion != source.AppVersion {
		return checked, memberSessionExpiredError()
	}
	if err := memberCheckConsentAtTx(ctx, tx, tenant, p.Config, identity.Subject, *source.AuthorizedAt); err != nil {
		return checked, memberSessionExpiredError()
	}
	if identity.UpstreamGrantId > 0 {
		var grant entity.PlatformMemberOauthGrant
		query := pgmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: identity.UpstreamGrantId, Status: "active"}).Fields("id")
		if login {
			query = query.LockShared()
		}
		if err := query.Scan(&grant); err != nil && !pgmodel.IsNoRows(err) {
			return checked, err
		}
		if grant.Id == 0 {
			return checked, memberSessionExpiredError()
		}
	}
	checked.provider = identity.Provider
	checked.updateIdentity = identity.LastAuthenticatedAt == nil || source.AuthorizedAt.After(identity.LastAuthenticatedAt.Time)
	return checked, nil
}

// issueMemberSession 从登录事务锁住的会员行读取改密要求。返回会话 ID，便于数据库提交失败时撤销尚未交给会员的会话。
func issueMemberSession(ctx context.Context, tenant string, member entity.TenantMember, version int64, source memberSessionSource, restored bool) (*model.MemberAuthResult, string, error) {
	source.PasswordRequest = member.PasswordChangeRequestId
	sid, err := memberoauth.Random()
	if err != nil {
		return nil, "", memberAuthError("member_auth.member_auth_unavailable")
	}
	maxAge := memberAccessTokenMaxAgeSeconds(ctx, tenant)
	accessToken, err := token.GenerateMemberAccessTokenWithSessionVersion(ctx, member.Id, tenant, member.Username, sid, version, maxAge)
	if err != nil {
		return nil, "", err
	}
	if err = saveMemberSourceSession(ctx, tenant, member.Id, sid, maxAge, source); err != nil {
		return nil, sid, memberAuthError("member_auth.member_auth_unavailable")
	}
	return &model.MemberAuthResult{Status: "authenticated", AccessToken: accessToken, TenantID: tenant, MemberID: member.Id, Username: member.Username, Nickname: member.Nickname, Restored: restored}, sid, nil
}

func (s *MemberAuthService) Logout(ctx context.Context, auth model.MemberPortalAuthenticatedInput) error {
	if !s.memberSvc.matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId, auth.SessionVersion) {
		return memberSessionExpiredError()
	}
	if err := tenancy.WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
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
