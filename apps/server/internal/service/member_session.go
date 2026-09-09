package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/memberoauth"
	"vogo/utility"

	"vogo/internal/security/safelog"
)

type memberSessionSource struct {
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
	if !strings.HasPrefix(raw, "{") {
		return memberSessionSource{Version: 1, SessionID: sid, Method: "password"}, portalMemberSessionValueMatches(raw, sid)
	}
	if json.Unmarshal([]byte(raw), &source) != nil || source.Version != 1 || !memberoauth.Equal(source.SessionID, sid) {
		return source, false
	}
	if source.Method == "password" {
		return source, source.IdentityID == 0 && source.ProviderID == 0
	}
	return source, (source.Method == "social" || source.Method == "sms") && source.IdentityID > 0 && source.IdentityVersion > 0 && source.SourceVersion > 0
}

func portalMemberSessionKey(tenantId string, memberId int64, sessionId string) string {
	return fmt.Sprintf("portal:member:session:%s:%d:%s", tenantId, memberId, sessionId)
}

func portalMemberSessionValueMatches(stored, current string) bool {
	return stored != "" && current != "" && stored == current
}

func (s *sMember) savePortalMemberSession(ctx context.Context, tenantId string, memberId int64, sessionId string, ttlSeconds int) error {
	if tenantId == "" || memberId <= 0 || sessionId == "" || ttlSeconds <= 0 {
		return fmt.Errorf("会员会话参数无效")
	}
	return saveMemberSourceSession(ctx, tenantId, memberId, sessionId, ttlSeconds, memberSessionSource{Method: "password"})
}

func saveMemberSourceSession(ctx context.Context, tenant string, member int64, sid string, ttl int, source memberSessionSource) error {
	if tenant == "" || member <= 0 || sid == "" || ttl <= 0 {
		return memberSessionExpiredError()
	}
	source.Version = 1
	source.SessionID = sid
	raw, err := json.Marshal(source)
	if err != nil {
		return err
	}
	if _, ok := decodeMemberSession(string(raw), sid); !ok {
		return memberSessionExpiredError()
	}
	return g.Redis().SetEX(ctx, portalMemberSessionKey(tenant, member, sid), string(raw), int64(ttl))
}

func (s *sMember) matchPortalMemberSession(ctx context.Context, tenantId string, memberId int64, sessionId string) bool {
	if tenantId == "" || memberId <= 0 || sessionId == "" {
		return false
	}
	value, err := g.Redis().Get(ctx, portalMemberSessionKey(tenantId, memberId, sessionId))
	if err != nil {
		g.Log().Warningf(ctx, "读取会员会话失败 error=%s", safelog.DiagnosticError(err))
		return false
	}
	source, ok := decodeMemberSession(value.String(), sessionId)
	if !ok {
		return false
	}
	if source.Method == "password" {
		return true
	}
	err = Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return validateMemberSourceTx(ctx, tx, tenantId, memberId, source)
	})
	return err == nil
}

func validateMemberSourceTx(ctx context.Context, tx gdb.TX, tenant string, member int64, source memberSessionSource) error {
	if source.Method == "sms" {
		var identity entity.TenantMemberPhoneIdentity
		if err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: tenant, Id: source.IdentityID, MemberId: member, Status: "active", SecurityVersion: source.IdentityVersion}).Fields("id").Scan(&identity); err != nil && !isNoRowsError(err) {
			return err
		}
		cfg, err := memberSMSConfigTx(ctx, tx, tenant, false)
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
	if err := dao.TenantMemberIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberIdentity{TenantId: tenant, Id: source.IdentityID, MemberId: member, Status: "active", SecurityVersion: source.IdentityVersion}).Fields("id,provider,identity_namespace,upstream_grant_id").Scan(&identity); err != nil && !isNoRowsError(err) {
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
		if err := dbmodel.PublicTX(ctx, tx, dao.PlatformMemberOauthGrant).Where(do.PlatformMemberOauthGrant{Id: identity.UpstreamGrantId, Status: "active"}).Fields("id").Scan(&grant); err != nil && !isNoRowsError(err) {
			return err
		}
		if grant.Id == 0 {
			return memberSessionExpiredError()
		}
	}
	return nil
}

func issueMemberAuthSession(ctx context.Context, tenant string, member entity.TenantMember, version int64, source memberSessionSource) (*model.MemberAuthResult, error) {
	sid, err := memberoauth.Random()
	if err != nil {
		return nil, memberAuthError("member_auth_unavailable")
	}
	token, err := utility.GenerateMemberAccessTokenWithSessionVersion(ctx, member.Id, tenant, member.Username, sid, version)
	if err != nil {
		return nil, err
	}
	if err = saveMemberSourceSession(ctx, tenant, member.Id, sid, utility.MemberAccessTokenMaxAgeSeconds(ctx), source); err != nil {
		return nil, memberAuthError("member_auth_unavailable")
	}
	return &model.MemberAuthResult{Status: "authenticated", AccessToken: token, TenantID: tenant, MemberID: member.Id, Username: member.Username, Nickname: member.Nickname}, nil
}

func (s *sMemberAuth) Logout(ctx context.Context, auth model.MemberPortalAuthenticatedInput) error {
	if !Member().matchPortalMemberSession(ctx, auth.TenantId, auth.MemberId, auth.SessionId) {
		return memberSessionExpiredError()
	}
	if err := Tenant().WithTenantContext(ctx, auth.TenantId, func(ctx context.Context, tx gdb.TX) error {
		_, err := validatePortalMemberTx(ctx, tx, auth, false)
		return err
	}); err != nil {
		return err
	}
	_, err := g.Redis().Del(ctx, portalMemberSessionKey(auth.TenantId, auth.MemberId, auth.SessionId))
	return err
}

func (s *sMember) cleanupPortalMemberSessions(ctx context.Context, tenantId string, memberId int64) {
	if tenantId == "" || memberId <= 0 {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=会员会话参数无效", tenantId, memberId)
		return
	}
	if err := deleteRedisKeysByPattern(ctx, portalMemberSessionKey(tenantId, memberId, "*")); err != nil {
		g.Log().Warningf(ctx, "清理会员会话缓存失败 tenantId=%s memberId=%d error=%s", tenantId, memberId, safelog.DiagnosticError(err))
	}
}
