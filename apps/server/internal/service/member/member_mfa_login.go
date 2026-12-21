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
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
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

// memberMfaPending 是票据绑定的登录：第一步已经确认的会员、会话版本、会话来源和是否恢复了本人注销的账号。
type memberMfaPending struct {
	Tenant   string              `json:"tenant"`
	MemberID int64               `json:"member"`
	Username string              `json:"username"`
	Version  int64               `json:"version"`
	Source   memberSessionSource `json:"source"`
	Restored bool                `json:"restored"`
}

func memberMfaTicketKey(ticket string) string {
	sum := sha256.Sum256([]byte(ticket))
	return memberMfaTicketKeyPrefix + hex.EncodeToString(sum[:])
}

// memberMfaEnabled 返回会员是否开启了二次验证（读最新状态，不加锁）。
func memberMfaEnabled(ctx context.Context, tenant string, memberID int64) (bool, error) {
	var member entity.TenantMember
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Fields("id, tenant_id, mfa_secret, mfa_enabled_at,status,valid_from,valid_until,locked_until").
			Where(do.TenantMember{TenantId: tenant, Id: memberID}).Scan(&member)
		if pgmodel.IsNoRows(err) {
			return nil
		}
		return err
	})
	if err == nil && !memberAvailable(member, time.Now()) {
		return false, memberAuthError("member.account_unavailable")
	}
	return member.Id > 0 && memberMfaSubject(member).Enabled(), err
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
	if _, err := g.Redis().Do(ctx, "EVAL", memberMfaIssueScript, 1, memberMfaTicketKey(ticket), string(payload), int(memberMfaTicketTTL/time.Second)); err != nil {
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
	key := memberMfaTicketKey(ticket)
	value, err := g.Redis().Do(ctx, "EVAL", memberMfaClaimScript, 1, key, memberMfaMaxAttempts)
	if err != nil {
		g.Log().Warningf(ctx, "读取会员二次验证票据失败 error=%s", safelog.DiagnosticError(err))
		return "", memberMfaPending{}, memberAuthError("member_auth.member_auth_unavailable")
	}
	var pending memberMfaPending
	if value.IsNil() || json.Unmarshal([]byte(value.String()), &pending) != nil || pending.Tenant == "" || pending.MemberID <= 0 {
		return "", memberMfaPending{}, memberAuthError("member_auth.mfa_ticket_invalid")
	}
	return key, pending, nil
}

// beginMemberLogin 是各种会员登录方式确认身份之后的收尾：会员开启了二次验证时只签发第二步票据（记一条「待二次验证」），
// 否则直接签发会话并记录这次完成的登录（含新设备、新地点提醒）。restored 表示这是本人注销、可以登录恢复的账号：
// 只过了第一步时不恢复，否则只知道密码（或收得到短信、拿得到第三方授权）的人不过二次验证就能把账号恢复回来；
// 没开二次验证的在这里恢复，开了的在 VerifyMfaLogin 第二步通过后恢复。
func beginMemberLogin(ctx context.Context, tenant string, member entity.TenantMember, version int64, source memberSessionSource, restored bool) (*model.MemberAuthResult, error) {
	enabled, err := memberMfaEnabled(ctx, tenant, member.Id)
	if err != nil {
		return nil, err
	}
	if enabled {
		ticket, err := startMemberMfa(ctx, memberMfaPending{Tenant: tenant, MemberID: member.Id, Username: member.Username, Version: version, Source: source, Restored: restored})
		if err != nil {
			return nil, err
		}
		if err := recordMemberLogin(ctx, tenant, member.Id, member.Username, true, false, memberMfaPendingKey); err != nil {
			g.Log().Warningf(ctx, "写入会员登录日志失败: %s", safelog.DiagnosticError(err))
		}
		return &model.MemberAuthResult{Status: "mfa_required", TenantID: tenant, MfaTicket: ticket}, nil
	}
	if restored {
		if err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			return restoreSelfDeletedMemberTx(ctx, tx, tenant, member.Id)
		}); err != nil {
			return nil, err
		}
	}
	return finishMemberLogin(ctx, tenant, member, version, source, restored)
}

// finishMemberLogin 签发会员会话并记录完成的登录。
func finishMemberLogin(ctx context.Context, tenant string, member entity.TenantMember, version int64, source memberSessionSource, restored bool) (*model.MemberAuthResult, error) {
	result, err := issueMemberSession(ctx, tenant, member, version, source, restored)
	if err != nil {
		return nil, err
	}
	if err := recordMemberLogin(ctx, tenant, member.Id, member.Username, true, true, memberLoginSuccessKey(source.Method)); err != nil {
		g.Log().Warningf(ctx, "写入会员登录日志失败: %s", safelog.DiagnosticError(err))
	}
	return result, nil
}

// VerifyMfaLogin 是会员登录第二步：凭第一步的票据和 6 位动态码或一个恢复码签发会话。票据最多尝试 5 次、成功即作废；
// 第一步之后会员被停用、删除，或会话版本变了（改了密码、关了二次验证等）都按票据失效处理。动态码错误写入登录日志并计入失败锁定。
func (s *MemberAuthService) VerifyMfaLogin(ctx context.Context, in model.MemberMfaVerifyInput) (*model.MemberAuthResult, error) {
	if err := memberAuthIPRate(ctx, "global", "mfa-verify-ip", memberMfaVerifyIPLimit, memberMfaVerifyIPWindowSec); err != nil {
		return nil, err
	}
	key, pending, err := claimMemberMfaTicket(ctx, in.Ticket)
	if err != nil {
		return nil, err
	}
	var member entity.TenantMember
	codeFailed := false
	err = withMemberAuthTenant(ctx, pending.Tenant, func(ctx context.Context, tx gdb.TX) error {
		query := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: pending.Tenant, Id: pending.MemberID})
		if pending.Restored {
			// 第一步登录的是本人注销的账号：第二步通过后才恢复，这里要读出还带删除标记的会员。
			query = query.Unscoped()
		}
		if err := query.LockUpdate().Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if !memberAvailable(member, time.Now()) || (member.DeletedAt != nil && !memberSelfDeletedRestorable(member)) {
			return memberAuthError("member_auth.mfa_ticket_invalid")
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, pending.Tenant, systemsession.SessionPrincipalMember, member.Id)
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if !systemsession.SessionVersionsMatch(version, pending.Version) {
			return memberAuthError("member_auth.mfa_ticket_invalid")
		}
		data, _, ok, err := systemcredential.MatchMfaCode(ctx, memberMfaSubject(member), in.Code, true)
		if err != nil {
			return err
		}
		if !ok {
			codeFailed = true
			return memberAuthError("member_auth.mfa_code_invalid")
		}
		if err := updateMemberMfaTx(ctx, tx, pending.Tenant, member.Id, data); err != nil {
			return err
		}
		// 票据在提交前删除，删除失败（并发请求已用掉）时回滚，同一张票据只能换一次会话。
		deleted, err := g.Redis().Do(ctx, "DEL", key)
		if err != nil {
			return memberAuthError("member_auth.member_auth_unavailable")
		}
		if deleted.Int() != 1 {
			return memberAuthError("member_auth.mfa_ticket_invalid")
		}
		if member.DeletedAt != nil {
			return restoreSelfDeletedMemberTx(ctx, tx, pending.Tenant, member.Id)
		}
		return nil
	})
	if codeFailed {
		if logErr := recordMemberLogin(ctx, pending.Tenant, pending.MemberID, pending.Username, false, false, memberMfaFailureKey); logErr != nil {
			g.Log().Warningf(ctx, "写入会员登录日志失败: %s", safelog.DiagnosticError(logErr))
		}
	}
	if err != nil {
		return nil, err
	}
	return finishMemberLogin(ctx, pending.Tenant, member, pending.Version, pending.Source, pending.Restored)
}
