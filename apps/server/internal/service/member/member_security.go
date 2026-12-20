package member

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/passwordreset"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemsession "vogo/internal/service/system/session"
)

// 登录和每次访问都检查有效期。人工锁定与按来源统计的密码失败限制相互独立。
func memberAvailable(m entity.TenantMember, now time.Time) bool {
	return m.Id > 0 && systemaccess.ActiveAt(now, m.Status, m.ValidFrom, m.ValidUntil) && (m.LockedUntil == nil || !now.Before(m.LockedUntil.Time))
}

// memberPasswordRequired 只看管理员设置的密码和改密要求。会员不受后台账号的密码有效天数约束。
func memberPasswordRequired(m entity.TenantMember, snapshot int64) bool {
	return m.LocalLoginEnabled && (m.MustChangePassword || (snapshot > 0 && snapshot == m.PasswordChangeRequestId))
}

func setupPathAllowed(path string, password, mfa bool) bool {
	if !password && !mfa {
		return true
	}
	switch path {
	case "/api/v1/member/profile", "/api/v1/member/logout":
		return true
	case "/api/v1/member/password/change":
		return password
	case "/api/v1/member/mfa", "/api/v1/member/mfa/setup", "/api/v1/member/mfa/enable":
		return !password && mfa
	}
	return false
}

// portalSessionKey 只在 AccessRequirements 通过后写入派生上下文，不能从外部构造。
type portalSessionKey struct{}
type checkedPortalSession struct {
	tenant, sid, method string
	member, version     int64
}

type portalAccessRow struct {
	ID                                                 int64
	Username                                           string
	Status                                             int
	ValidFrom, ValidUntil, LockedUntil                 *gtime.Time
	LocalLoginEnabled, MustChangePassword, MfaRequired bool
	PasswordChangeRequestId                            int64
	MfaEnabledAt                                       *gtime.Time
	TenantStatus                                       int
	TenantExpireAt                                     *gtime.Time
	SessionVersion                                     int64
	TenantMfa                                          string
}

func (r portalAccessRow) tenantRequiresMfa() bool {
	return systemconfig.ParseRuntimeBool(r.TenantMfa, false)
}

// 本次请求的只读检查合并成一条查询。写入时仍由 validatePortalMemberTx 加锁复核。
// MemberMfaRequiredKey 是本租户独立的布尔值，不继承、无限额，缺省 false。
// 若定义或 RuntimeValueForTenantTx 的读取规则变化，需要同步这里的配置连接。
func portalAccessTx(ctx context.Context, tx gdb.TX, a model.MemberPortalAuthenticatedInput) (portalAccessRow, error) {
	var row portalAccessRow
	err := pgmodel.PublicTX(ctx, tx, dao.Tenant).As("t").Unscoped().
		InnerJoin("tenant_member m", "m.tenant_id=t.id AND m.deleted_at IS NULL").
		LeftJoin("auth_session_version v", "v.tenant_id=m.tenant_id AND v.principal_type='member' AND v.principal_id=m.id").
		LeftJoin("sys_config c", "c.tenant_id=m.tenant_id AND c.key='"+systemconfig.MemberMfaRequiredKey+"' AND c.status=1 AND c.deleted_at IS NULL").
		Fields("m.id,m.username,m.status,m.valid_from,m.valid_until,m.locked_until,m.local_login_enabled,m.must_change_password,m.password_change_request_id,m.mfa_required,m.mfa_enabled_at,t.status AS tenant_status,t.expire_at AS tenant_expire_at,v.version AS session_version,c.value AS tenant_mfa").
		Where("t.id", a.TenantId).WhereNull("t.deleted_at").Where("m.tenant_id", a.TenantId).Where("m.id", a.MemberId).Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return row, err
	}
	tenant := entity.Tenant{Id: a.TenantId, Status: row.TenantStatus, ExpireAt: row.TenantExpireAt}
	m := entity.TenantMember{Id: row.ID, Status: row.Status, ValidFrom: row.ValidFrom, ValidUntil: row.ValidUntil, LockedUntil: row.LockedUntil}
	if !memberTenantUsable(tenant) || !memberAvailable(m, time.Now()) || row.Username != a.Username || !systemsession.SessionVersionsMatch(row.SessionVersion, a.SessionVersion) {
		return row, memberSessionExpiredError()
	}
	return row, nil
}

// AccessRequirements 每个受保护请求都重新读会话和策略。只有本请求下游能复用成功结果。
func (s *MemberService) AccessRequirements(ctx context.Context, a model.MemberPortalAuthenticatedInput, path string) (context.Context, bool, bool, error) {
	if a.TenantId == "" || a.MemberId <= 0 || a.Username == "" || a.SessionId == "" || a.SessionVersion <= 0 {
		return ctx, false, false, memberSessionExpiredError()
	}
	source, ok := readPortalMemberSession(ctx, a.TenantId, a.MemberId, a.SessionId)
	if !ok {
		return ctx, false, false, memberSessionExpiredError()
	}
	var password, mfa bool
	err := tenancy.Service().WithTenantContext(ctx, a.TenantId, func(ctx context.Context, tx gdb.TX) error {
		row, e := portalAccessTx(ctx, tx, a)
		if e != nil {
			return e
		}
		if source.Method != "password" {
			if e = validateMemberSourceTx(ctx, tx, a.TenantId, a.MemberId, source); e != nil {
				return e
			}
		}
		password = memberPasswordRequired(entity.TenantMember{LocalLoginEnabled: row.LocalLoginEnabled, MustChangePassword: row.MustChangePassword, PasswordChangeRequestId: row.PasswordChangeRequestId}, source.PasswordRequest)
		mfa = row.MfaEnabledAt == nil && (row.MfaRequired || row.tenantRequiresMfa())
		if !setupPathAllowed(path, password, mfa) {
			if password {
				return inputerror.Invalid("access.password_change_requested")
			}
			return inputerror.Invalid("access.mfa_setup_required")
		}
		return nil
	})
	if err != nil {
		return ctx, password, mfa, err
	}
	session := checkedPortalSession{tenant: a.TenantId, member: a.MemberId, sid: a.SessionId, version: a.SessionVersion, method: source.Method}
	return context.WithValue(ctx, portalSessionKey{}, session), password, mfa, nil
}

func memberSessionPolicy(ctx context.Context, tenant string, id int64) (int64, error) {
	var m entity.TenantMember
	err := withMemberAuthTenant(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Fields("id,status,valid_from,valid_until,locked_until,password_change_request_id").
			Where(do.TenantMember{TenantId: tenant, Id: id}).Scan(&m); err != nil {
			return err
		}
		if !memberAvailable(m, time.Now()) {
			return inputerror.Invalid("member.account_unavailable")
		}
		return nil
	})
	return m.PasswordChangeRequestId, err
}

// PasswordResetSubject 返回会员自助找回时同一渠道和账号对应的验证码凭证，后台代发和撤销都用它，账号大小写与自助找回一致。
func PasswordResetSubject(tenant, channel, phone, username string) (passwordreset.Subject, error) {
	target, err := newMemberPasswordResetTarget(tenant, channel, phone, username)
	if err != nil {
		return passwordreset.Subject{}, err
	}
	return target.subject(), nil
}
