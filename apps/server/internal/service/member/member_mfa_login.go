package member

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	membersessions "vogo/internal/service/member/sessioncache"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
)

// 会员登录第二步的票据：与后台相同，密码（或短信、第三方授权）通过后 5 分钟内输入动态码，最多试 5 次，用完或成功即作废。
const (
	memberMfaTicketTTL         = 5 * time.Minute
	memberMfaMaxAttempts       = 5
	memberMfaTicketBytes       = 32
	memberMfaTicketKeyPrefix   = "vogo:member:mfa-ticket:"
	memberMfaVerifyIPLimit     = 30
	memberMfaVerifyIPWindowSec = 300
)

// memberMfaIssueScript 保存票据：键是票据的哈希，值是票据绑定的登录（JSON）和已尝试次数。
const memberMfaIssueScript = `redis.call('HSET',KEYS[1],'p',ARGV[1],'a',0);redis.call('EXPIRE',KEYS[1],ARGV[2]);return 1`

// memberMfaClaimScript 领取一次尝试：票据不存在返回空；尝试次数超过上限时删除票据并返回空。
const memberMfaClaimScript = `local p=redis.call('HGET',KEYS[1],'p');if not p then return false end;local a=redis.call('HINCRBY',KEYS[1],'a',1);if a>tonumber(ARGV[1]) then redis.call('DEL',KEYS[1]);return false end;return p`

// memberMfaPending 是票据绑定的登录：第一步已经确认的会员、会话版本、会话来源及是否需要在验证完成后恢复本人注销的账号。
type memberMfaPending struct {
	Tenant   string              `json:"tenant"`
	MemberID int64               `json:"member"`
	Username string              `json:"username"`
	Version  int64               `json:"version"`
	Source   memberSessionSource `json:"source"`
	Restore  bool                `json:"restore"`
}

func memberMfaTicketKey(tenant, ticket string) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + ticket))
	return memberMfaTicketKeyPrefix + hex.EncodeToString(sum[:])
}

// startMemberMfa 第一步通过、会员开启了二次验证时签发第二步票据：32 字节随机数，Redis 只存哈希，5 分钟有效。
func startMemberMfa(ctx context.Context, pending memberMfaPending) (string, error) {
	raw := make([]byte, memberMfaTicketBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", memberAuthError("member_auth.member_auth_unavailable")
	}
	payload, err := json.Marshal(pending)
	if err != nil {
		return "", err
	}
	ticket := base64.RawURLEncoding.EncodeToString(raw)
	if _, err := g.Redis().Do(ctx, "EVAL", memberMfaIssueScript, 1, memberMfaTicketKey(pending.Tenant, ticket), string(payload), int(memberMfaTicketTTL/time.Second)); err != nil {
		g.Log().Warningf(ctx, "保存会员二次验证票据失败 error=%s", safelog.DiagnosticError(err))
		return "", memberAuthError("member_auth.member_auth_unavailable")
	}
	return ticket, nil
}

// claimMemberMfaTicket 领取一次尝试；票据格式不对、不存在、过期或次数用完都按失效处理。
func claimMemberMfaTicket(ctx context.Context, ticket string) (string, memberMfaPending, error) {
	ticket = strings.TrimSpace(ticket)
	if decoded, err := base64.RawURLEncoding.DecodeString(ticket); err != nil || len(decoded) != memberMfaTicketBytes {
		return "", memberMfaPending{}, memberAuthError("member_auth.mfa_ticket_invalid")
	}
	// 先从访问域名得到租户，再领取验证次数。其他站点不能消费此票据或耗尽尝试次数。
	tenant, err := memberPublicTenant(ctx)
	if err != nil {
		return "", memberMfaPending{}, err
	}
	key := memberMfaTicketKey(tenant, ticket)
	value, err := g.Redis().Do(ctx, "EVAL", memberMfaClaimScript, 1, key, memberMfaMaxAttempts)
	if err != nil {
		g.Log().Warningf(ctx, "读取会员二次验证票据失败 error=%s", safelog.DiagnosticError(err))
		return "", memberMfaPending{}, memberAuthError("member_auth.member_auth_unavailable")
	}
	var pending memberMfaPending
	if value.IsNil() || json.Unmarshal([]byte(value.String()), &pending) != nil || pending.Tenant != tenant || pending.MemberID <= 0 {
		return "", memberMfaPending{}, memberAuthError("member_auth.mfa_ticket_invalid")
	}
	return key, pending, nil
}

// beginMemberLogin 是密码、短信、第三方和扫码登录的共同入口。restore 只表示第一步遇到本人注销的账号。
func beginMemberLogin(ctx context.Context, tenant string, member entity.TenantMember, version int64, source memberSessionSource, restore bool) (*model.MemberAuthResult, error) {
	pending := memberMfaPending{Tenant: tenant, MemberID: member.Id, Username: member.Username, Version: version, Source: source, Restore: restore}
	return finishMemberLogin(ctx, pending, "", "")
}

// VerifyMfaLogin 是会员登录的第二步。领取尝试次数后，仍须在会员行锁内检查原登录和票据是否有效。
func (s *MemberAuthService) VerifyMfaLogin(ctx context.Context, in model.MemberMfaVerifyInput) (*model.MemberAuthResult, error) {
	if err := memberAuthIPRate(ctx, "global", "mfa-verify-ip", memberMfaVerifyIPLimit, memberMfaVerifyIPWindowSec); err != nil {
		return nil, err
	}
	key, pending, err := claimMemberMfaTicket(ctx, in.Ticket)
	if err != nil {
		return nil, err
	}
	return finishMemberLogin(ctx, pending, key, in.Code)
}

// lockedMemberTx 在认证锁和行锁内复核第一步的身份。恢复资格必须和第一步一致，
// 因而两张恢复票据并发时，后来的请求不能把已经恢复的账号再当作本次恢复。
func (p memberMfaPending) lockedMemberTx(ctx context.Context, tx gdb.TX, invalidKey string) (entity.TenantMember, memberSourceCheck, error) {
	var m entity.TenantMember
	usable, err := memberTenantUsableIn(pgmodel.PublicTX(ctx, tx, dao.Tenant), p.Tenant)
	if err != nil {
		return m, memberSourceCheck{}, err
	}
	if !usable {
		return m, memberSourceCheck{}, memberAuthError(invalidKey)
	}
	query := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: p.Tenant, Id: p.MemberID})
	if p.Restore {
		query = query.Unscoped()
	}
	if err := query.Fields("id,tenant_id,username,nickname,local_login_enabled,status,valid_from,valid_until,locked_until," +
		"deleted_at,deleted_by,released_at,anonymized_at,password_change_request_id,mfa_secret,mfa_enabled_at,mfa_last_used_step,mfa_recovery_codes").
		LockUpdate().Scan(&m); err != nil && !pgmodel.IsNoRows(err) {
		return m, memberSourceCheck{}, err
	}
	if !memberAvailable(m, time.Now()) || m.Username != p.Username || (p.Restore && !memberSelfDeletedRestorable(m)) ||
		(m.MfaEnabledAt != nil && !memberMfaSubject(m).Enabled()) {
		return m, memberSourceCheck{}, memberAuthError(invalidKey)
	}
	version, err := systemsession.CurrentSessionVersionTx(ctx, tx, p.Tenant, systemsession.SessionPrincipalMember, m.Id)
	if err != nil && !pgmodel.IsNoRows(err) {
		return m, memberSourceCheck{}, err
	}
	if !systemsession.SessionVersionsMatch(version, p.Version) {
		return m, memberSourceCheck{}, memberAuthError(invalidKey)
	}
	if p.Source.Method == "password" {
		if !m.LocalLoginEnabled {
			return m, memberSourceCheck{}, memberAuthError(invalidKey)
		}
		return m, memberSourceCheck{}, nil
	}
	checked, err := memberSourceProviderTx(ctx, tx, p.Tenant, m.Id, p.Source, true)
	if msg, ok := inputerror.Message(err); ok && msg.Key == "member.session_expired" {
		return m, memberSourceCheck{}, memberAuthError(invalidKey)
	}
	return m, checked, err
}

// recordSuccessTx 只有全部验证通过才更新登录时间、恢复标记及身份事件。未完成验证不能改变身份撤销使用的最近认证时间。
func (p memberMfaPending) recordSuccessTx(ctx context.Context, tx gdb.TX, checked memberSourceCheck) error {
	if p.Restore {
		if err := restoreSelfDeletedMemberTx(ctx, tx, p.Tenant, p.MemberID); err != nil {
			return err
		}
	}
	now := gtime.Now()
	if err := pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: p.Tenant, Id: p.MemberID}).
		Data(do.TenantMember{LastLoginAt: now}).Update()); err != nil {
		return err
	}
	if p.Source.Method == "password" {
		return nil
	}
	// 租户认证锁覆盖检查和更新。并行授权可能按相反顺序完成，只记录时间较新的授权及其配置。
	if checked.updateIdentity {
		if err := pgmodel.RequireOne(dao.TenantMemberIdentity.Ctx(ctx).TX(tx).
			Where(do.TenantMemberIdentity{TenantId: p.Tenant, Id: p.Source.IdentityID, MemberId: p.MemberID, Status: "active", SecurityVersion: p.Source.IdentityVersion}).
			WhereNull("released_at").Data(do.TenantMemberIdentity{LastAuthenticatedAt: gtime.New(*p.Source.AuthorizedAt), LastProviderId: p.Source.ProviderID}).Update()); err != nil {
			return err
		}
	}
	return memberAuthAuditTx(ctx, tx, p.Tenant, p.MemberID, p.Source.IdentityID, checked.provider, "login", "success")
}

// finishMemberLogin 第一步需要二次验证时只签发票据。其余情况在同一事务里核对身份、消费验证器或恢复码、
// 恢复账号并发放会话。签发失败时回滚数据库；提交失败时清理尚未交给会员的会话。
func finishMemberLogin(ctx context.Context, p memberMfaPending, key, code string) (*model.MemberAuthResult, error) {
	if p.Restore {
		// 普通登录在租户维护期间仍允许，恢复账号是业务写入，须遵守维护锁。
		ctx = bizctx.WithValues(ctx, bizctx.Values{WriteRequest: true})
	}
	invalidKey := "member.account_unavailable"
	if key != "" {
		invalidKey = "member_auth.mfa_ticket_invalid"
	}
	var result *model.MemberAuthResult
	var sid string
	awaitingCode, codeFailed := false, false
	err := withMemberAuthTenant(ctx, p.Tenant, func(ctx context.Context, tx gdb.TX) error {
		member, checked, err := p.lockedMemberTx(ctx, tx, invalidKey)
		if err != nil {
			return err
		}
		subject := memberMfaSubject(member)
		if key == "" && subject.Enabled() {
			awaitingCode = true
			return nil
		}
		if key != "" {
			if !subject.Enabled() {
				return memberAuthError(invalidKey)
			}
			data, _, ok, err := systemcredential.MatchMfaCode(ctx, subject, code, true)
			if err != nil {
				return err
			}
			if !ok {
				codeFailed = true
				return memberAuthError("member_auth.mfa_code_invalid")
			}
			// 排队时可能已经过期，或被另一个请求消费。删除成功才能继续。
			deleted, err := g.Redis().Do(ctx, "DEL", key)
			if err != nil {
				return memberAuthError("member_auth.member_auth_unavailable")
			}
			if deleted.Int() != 1 {
				return memberAuthError(invalidKey)
			}
			if err := updateMemberMfaTx(ctx, tx, p.Tenant, member.Id, data); err != nil {
				return err
			}
		}
		if err := p.recordSuccessTx(ctx, tx, checked); err != nil {
			return err
		}
		result, sid, err = issueMemberSession(ctx, p.Tenant, member, p.Version, p.Source, p.Restore)
		return err
	})
	if err != nil {
		if sid != "" {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if cleanupErr := membersessions.Remove(cleanup, p.Tenant, p.MemberID, sid); cleanupErr != nil {
				g.Log().Warningf(ctx, "清理未签发的会员会话失败 error=%s", safelog.DiagnosticError(gerror.Cause(cleanupErr)))
			}
		}
		if codeFailed {
			p.logAttempt(ctx, false, false, memberMfaFailureKey)
		}
		return nil, err
	}
	if awaitingCode {
		ticket, err := startMemberMfa(ctx, p)
		if err != nil {
			return nil, err
		}
		p.logAttempt(ctx, true, false, memberMfaPendingKey)
		return &model.MemberAuthResult{Status: "mfa_required", TenantID: p.Tenant, MfaTicket: ticket}, nil
	}
	p.logAttempt(ctx, true, true, memberLoginSuccessKey(p.Source.Method))
	return result, nil
}

func (p memberMfaPending) logAttempt(ctx context.Context, success, completed bool, message string) {
	if err := recordMemberLogin(ctx, p.Tenant, p.MemberID, p.Username, success, completed, message); err != nil {
		g.Log().Warningf(ctx, "写入会员登录日志失败 error=%s", safelog.DiagnosticError(err))
	}
}
