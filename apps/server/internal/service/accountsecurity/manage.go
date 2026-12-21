// Package accountsecurity 统一管理后台账号与会员的安全操作。两类目标始终使用各自的授权、数据范围、身份和会话。
package accountsecurity

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	memberservice "vogo/internal/service/member"
	membersessions "vogo/internal/service/member/sessioncache"
	"vogo/internal/service/notification/inbox"
	"vogo/internal/service/passwordreset"
	"vogo/internal/service/securityevent"
	smsservice "vogo/internal/service/sms"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

type target struct {
	tenant                                                                       string
	id                                                                           int64
	member                                                                       bool
	username, email, phone                                                       string
	active, local, super, first, verifiedEmail, verifiedPhone, required, initial bool
	enabled, changed, locked, from, until                                        *gtime.Time
	request                                                                      int64
	remaining                                                                    int
}

// stepUpActions 是会削弱账号保护的操作，执行前复核操作人的动态码；重置二次验证在两端原有接口里复核。
// 锁定、解锁、下线、有效期、改密要求、开启二次验证要求和各类发送不复核，与用户管理、在线用户等原有入口一致。
var stepUpActions = []string{"rebind", "renew-codes", "cancel-mfa"}

func realm(member bool) string {
	if member {
		return "member:tenant-member"
	}
	return "system:user"
}
func denied() error  { return inputerror.New(consts.CodeNoPermission, "access.forbidden") }
func invalid() error { return inputerror.Invalid("user.security_unavailable") }

// 区分查询、账号策略、设备、发送和单独授权的动作。路由的权限并集不能代替这里的精确检查。
func permission(member bool, action string) string {
	prefix := realm(member) + ":"
	switch action {
	case "require", "cancel":
		if member {
			return prefix + "force-password-change"
		}
	case "lock", "unlock":
		return prefix + action
	case "clear-failures":
		return prefix + "unlock"
	case "validity", "require-mfa", "cancel-mfa":
		return prefix + "policy"
	case "rebind", "renew-codes":
		if member {
			return prefix + "reset-mfa"
		}
		return prefix + "resetMfa"
	case "kick":
		if member {
			return prefix + "kick"
		}
		return "security:online:kick"
	case "device":
		return prefix + "device"
	case "reset-email", "reset-sms", "cancel-reset", "invite", "cancel-invite", "verify-email", "verify-phone", "notify", "assist-email", "assist-phone", "assist-unbind", "assist-password":
		return prefix + "delivery"
	}
	return ""
}

func loadTx(ctx context.Context, tx gdb.TX, member bool, id int64, write bool) (target, error) {
	tenant, actor := bizctx.TenantID(ctx), bizctx.UserID(ctx)
	a := target{tenant: tenant, id: id, member: member}
	if id <= 0 || tenant == "" || actor <= 0 {
		return a, denied()
	}
	now := time.Now()
	if member {
		if err := memberservice.CheckSecurityScopeTx(ctx, tx, id); err != nil {
			return a, err
		}
		var m entity.TenantMember
		q := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: tenant, Id: id})
		if write {
			q = q.LockUpdate()
		}
		if err := q.Scan(&m); err != nil && !pgmodel.IsNoRows(err) {
			return a, err
		}
		if m.Id == 0 {
			return a, inputerror.Invalid("member.not_found")
		}
		a.username, a.email = m.Username, m.Email
		a.local = m.LocalLoginEnabled && m.Password != ""
		a.verifiedEmail = m.EmailVerifiedAt != nil
		a.active = systemaccess.ActiveAt(now, m.Status, m.ValidFrom, m.ValidUntil)
		a.first = m.LastLoginAt == nil
		a.required, a.initial, a.enabled, a.changed = m.MfaRequired, m.MustChangePassword, m.MfaEnabledAt, m.PasswordChangedAt
		a.request, a.locked, a.from, a.until = m.PasswordChangeRequestId, m.LockedUntil, m.ValidFrom, m.ValidUntil
		a.remaining = len((systemcredential.MfaSubject{MfaRecoveryCodes: m.MfaRecoveryCodes}).RecoveryHashes())
	} else {
		if write && actor == id {
			return a, denied()
		}
		if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, id); err != nil {
			return a, err
		}
		role, err := systemaccess.PlatformSuperAdminRoleIdTx(ctx, tx, tenant, write)
		if err != nil {
			return a, err
		}
		if actor != id {
			a.super, err = systemguard.EnsureAccountManageableTx(ctx, tx, tenant, actor, role, id)
			if err != nil {
				return a, err
			}
		}
		var u entity.AdminUser
		q := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: id})
		if write {
			q = q.LockUpdate()
		}
		if err := q.Scan(&u); err != nil && !pgmodel.IsNoRows(err) {
			return a, err
		}
		if u.Id == 0 {
			return a, inputerror.Invalid("user.not_found")
		}
		a.username, a.email, a.phone = u.Username, u.Email, u.Phone
		a.local = u.LocalLoginEnabled && u.IdentitySourceId == 0 && u.Password != ""
		a.verifiedEmail, a.verifiedPhone = u.EmailVerifiedAt != nil, u.PhoneVerifiedAt != nil
		a.active = systemaccess.ActiveAt(now, u.Status, u.ValidFrom, u.ValidUntil)
		a.first = u.LastLoginAt == nil
		a.required, a.initial, a.enabled, a.changed = u.MfaRequired, u.MustChangePassword, u.MfaEnabledAt, u.PasswordChangedAt
		a.request, a.locked, a.from, a.until = u.PasswordChangeRequestId, u.LockedUntil, u.ValidFrom, u.ValidUntil
		a.remaining = len((systemcredential.MfaSubject{MfaRecoveryCodes: u.MfaRecoveryCodes}).RecoveryHashes())
	}
	return a, nil
}

func Overview(ctx context.Context, member bool, id int64) (*model.AccountSecurity, error) {
	tenant := bizctx.TenantID(ctx)
	if err := systemaccess.RequireAccessCode(ctx, realm(member)+":security", "access.forbidden"); err != nil {
		return nil, err
	}
	out := &model.AccountSecurity{}
	var showPhone, showEmail bool
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		a, err := loadTx(ctx, tx, member, id, false)
		if err != nil {
			return err
		}
		fp, err := systemaccess.CurrentFieldPermissionsTx(ctx, tx, tenant, bizctx.UserID(ctx))
		if err != nil {
			return err
		}
		showPhone, showEmail = fp.CanView(realm(member), "phone"), fp.CanView(realm(member), "email")
		if fp.CanView(realm(member), "username") {
			out.Username = a.username
		}
		out.Local = a.local
		out.Active = a.signInAllowed()
		out.ChangeRequested, out.MustChange = a.request != 0, a.initial
		out.MfaEnabled, out.MfaRequired, out.MfaSince, out.RecoveryCount = a.enabled != nil, a.required, viewtime.Format(a.enabled), a.remaining
		out.TenantMfaRequired = !member && systemcredential.AdminMfaRequiredTx(ctx, tx, tenant)
		if !member {
			out.PasswordExpired = systemcredential.AdminPasswordExpiredTx(ctx, tx, tenant, a.changed, a.local, 0)
		}
		if a.local {
			out.PasswordChangedAt = viewtime.Format(a.changed)
		}
		if a.locked != nil && a.locked.After(gtime.Now()) {
			out.LockedUntil = viewtime.Format(a.locked)
		}
		out.ValidFrom, out.ValidUntil = viewtime.Format(a.from), viewtime.Format(a.until)
		if member {
			out.TenantMfaRequired = memberservice.TenantMfaRequiredTx(ctx, tx, tenant)
			if _, err = memberservice.SecurityBindingsTx(ctx, tx, tenant, id, false, out); err != nil {
				return err
			}
		} else {
			out.LoginPhone, out.PhoneVerified = securityevent.Mask(a.phone), a.verifiedPhone
		}
		if !showPhone {
			out.LoginPhone = ""
			out.PhoneVerified = false
		}
		if showEmail {
			out.Mail, out.MailVerified = securityevent.Mask(a.email), a.verifiedEmail
		}
		out.CanInvite = a.invitable() && showEmail
		return nil
	})
	if err != nil {
		return nil, err
	}
	opt := passwordreset.ChannelOptions(ctx, tenant)
	out.CanMail = opt.Email
	out.CanSms = opt.SMS
	if !member && out.LoginPhone != "" && !out.PhoneVerified {
		out.CanSms, err = smsservice.VerificationCodeSMSReady(ctx, tenant, phoneVerificationTemplate)
		if err != nil {
			out.CanSms = false
		}
	}
	out.CanInvite = out.CanInvite && out.CanMail
	if member {
		out.Devices, err = memberservice.MemberDevices(ctx, tenant, id, "")
	} else {
		out.Devices, err = systemsession.AdminDevices(ctx, tenant, id, "")
	}
	if err != nil {
		return nil, err
	}
	out.Events = securityevent.List(ctx, realm(member), tenant, id, showPhone, showEmail)
	return out, nil
}

func Apply(ctx context.Context, c model.SecurityCommand) error {
	ids, err := batchids.NormalizeInt64(c.IDs)
	if err != nil {
		return err
	}
	code := permission(c.Member, c.Action)
	if code == "" || (len(ids) > 1 && !slices.Contains([]string{"lock", "unlock", "require", "cancel", "kick", "validity", "require-mfa", "cancel-mfa", "invite"}, c.Action)) {
		return denied()
	}
	if err = systemaccess.RequireAccessCode(ctx, code, "access.forbidden"); err != nil {
		return err
	}
	if err = operlog.Require(ctx); err != nil {
		return err
	}
	switch c.Action {
	case "require":
		operlog.ReportAction(ctx, "password-change-request")
	case "cancel":
		operlog.ReportAction(ctx, "cancel-password-change-request")
	case "lock", "unlock":
		operlog.ReportAction(ctx, c.Action)
	default:
		operlog.ReportAction(ctx, "security-"+c.Action)
	}
	// 重新绑定会清除原验证器并强制再次绑定，先检查能否绑定，再复核操作人。
	if c.Action == "require-mfa" || c.Action == "rebind" {
		if err := systemconfig.CheckMfaRequirement(ctx); err != nil {
			return err
		}
	}
	if slices.Contains(stepUpActions, c.Action) {
		if err = protection.VerifyOperatorCode(ctx, c.OperatorCode); err != nil {
			return err
		}
	}
	if c.Action == "validity" {
		if err = systemaccess.ValidateAccountValidityWindow(c.From, c.Until); err != nil {
			return err
		}
		if !c.Member {
			if err = systemaccess.RequireAccessCode(ctx, "system:user:edit", "access.forbidden"); err != nil {
				return err
			}
		}
	}
	if c.Action == "lock" && (c.Until == nil || !c.Until.After(gtime.Now())) {
		return invalid()
	}
	if c.Action == "device" && len(c.Device) != 64 {
		return invalid()
	}
	tenant := bizctx.TenantID(ctx)
	slices.Sort(ids)
	var pending []delivery
	var device target
	txCtx, afterCommit := tenancy.WithAfterCommitHooks(ctx)
	err = tenancy.WithTenantContext(txCtx, tenant, func(ctx context.Context, tx gdb.TX) error {
		// 后台账号的锁定由 systemuser.Lock 自己守住最后一个可用管理员，这里只为有效期守。
		var admins systemguard.TenantAdminGuard
		if !c.Member && c.Action == "validity" {
			var e error
			admins, e = systemguard.GuardTenantAdminsTx(ctx, tx, tenant)
			if e != nil {
				return e
			}
		}
		for _, id := range ids {
			a, e := loadTx(ctx, tx, c.Member, id, true)
			if e != nil {
				return e
			}
			if c.Action == "device" {
				// 先检查目标和权限。设备可能已经退出，只有实际下线后才发通知、记成功。
				device = a
				continue
			}
			if strings.HasSuffix(code, ":delivery") {
				d, e := a.prepareTx(ctx, tx, c.Action)
				if e != nil {
					return e
				}
				pending = append(pending, d)
			} else if e = a.changeTx(ctx, tx, c); e != nil {
				return e
			}
			if e = a.recordTx(ctx, tx, c.Action); e != nil {
				return e
			}
		}
		if !c.Member && c.Action == "validity" {
			return admins.EnsureRemainTx(ctx, tx)
		}
		return nil
	})
	if err != nil {
		return err
	}
	afterCommit(ctx)
	if c.Action == "device" {
		if c.Member {
			_, err = memberservice.MemberDevices(ctx, tenant, ids[0], c.Device)
		} else {
			_, err = systemsession.AdminDevices(ctx, tenant, ids[0], c.Device)
		}
		if err != nil {
			return err
		}
		if err = tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			return device.recordTx(ctx, tx, c.Action)
		}); err != nil {
			return err
		}
	}
	for _, d := range pending {
		if e := d.send(ctx); e != nil {
			err = e
		}
	}
	if len(pending) == 0 {
		RecordCompleted(ctx, c.Member, c.Action, ids...)
	}
	return err
}

func (a target) recordTx(ctx context.Context, tx gdb.TX, action string) error {
	if err := a.notifyTx(ctx, tx, action); err != nil {
		return err
	}
	typ := "admin_user"
	if a.member {
		typ = "tenant_member"
	}
	operlog.Record(ctx, typ, action, strconv.FormatInt(a.id, 10), nil, nil)
	return nil
}

func (a target) notifyTx(ctx context.Context, tx gdb.TX, action string) error {
	if strings.HasPrefix(action, "reset-") || strings.HasPrefix(action, "verify-") || action == "invite" {
		return nil
	}
	content := map[string]string{
		"assist-email":    "inbox.account_security_assist-email",
		"assist-phone":    "inbox.account_security_assist-phone",
		"assist-unbind":   "inbox.account_security_assist-unbind",
		"assist-password": "inbox.account_security_assist-password",
		"renew-codes":     "inbox.account_security_renew-codes",
		"notify":          "inbox.account_security_notify",
	}[action]
	if content == "" {
		content = "inbox.account_security_changed"
	}
	notice := inbox.SystemText{TitleKey: "inbox.account_security_title", ContentKey: content}
	if a.member {
		return memberservice.SecurityNoticeTx(ctx, tx, a.tenant, a.id, notice)
	}
	return inbox.RecordSystemTx(ctx, tx, a.tenant, "system", inbox.AccountSecurityPrefix+strconv.FormatInt(snowflake.GenID(), 10), a.id, notice)
}

// adminSharedTx 让后台账号的锁定、解锁、全部下线沿用用户管理和在线用户的同一份实现，在本事务里执行。
func (a target) adminSharedTx(ctx context.Context, action string, until *gtime.Time) (bool, error) {
	switch action {
	case "lock":
		return true, systemuser.Default().Lock(ctx, a.id, until)
	case "unlock":
		return true, systemuser.Default().Unlock(ctx, a.id)
	case "kick":
		return true, onlineSvc.Kick(ctx, []int64{a.id})
	}
	return false, nil
}

func (a target) changeTx(ctx context.Context, tx gdb.TX, c model.SecurityCommand) error {
	if !a.member {
		if handled, err := a.adminSharedTx(ctx, c.Action, c.Until); handled {
			return err
		}
	}
	actor := bizctx.UserID(ctx)
	u := do.AdminUser{UpdatedBy: actor}
	m := do.TenantMember{UpdatedBy: actor}
	var nullable g.Map
	revoke := false
	switch c.Action {
	case "require", "cancel":
		if !a.local || !a.member {
			return invalid()
		}
		if (a.request != 0) == (c.Action == "require") {
			return nil
		}
		m.PasswordChangeRequestId = 0
		if c.Action == "require" {
			m.PasswordChangeRequestId = snowflake.GenID()
		}
	case "lock": // 只有会员走到这里，后台账号见 adminSharedTx。
		if a.locked != nil && a.locked.After(c.Until) {
			if err := systemaccess.RequireAccessCode(ctx, realm(a.member)+":unlock", "access.forbidden"); err != nil {
				return err
			}
		}
		m.LockedUntil = c.Until
		revoke = true
	case "unlock": // 只有会员走到这里，后台账号见 adminSharedTx。
		now := gtime.Now()
		m.LockedUntil, m.LoginFailureResetAt = now, now
	case "clear-failures":
		now := gtime.Now()
		u.LoginFailureResetAt, m.LoginFailureResetAt = now, now
	case "validity":
		if a.super && (c.From != nil || c.Until != nil) {
			return denied()
		}
		fp, err := systemaccess.CurrentFieldPermissionsTx(ctx, tx, a.tenant, actor)
		if err != nil {
			return err
		}
		if !fp.CanEdit(realm(a.member), "validFrom") || !fp.CanEdit(realm(a.member), "validUntil") {
			return denied()
		}
		nullable = g.Map{"valid_from": c.From, "valid_until": c.Until, "updated_by": actor}
		revoke = true
	case "require-mfa", "cancel-mfa", "rebind":
		require := c.Action != "cancel-mfa"
		u.MfaRequired, m.MfaRequired = require, require
		if c.Action == "rebind" {
			if a.enabled == nil {
				return invalid()
			}
			if err := systemaccess.RequireAccessCode(ctx, realm(a.member)+":policy", "access.forbidden"); err != nil {
				return err
			}
			nullable = systemcredential.ClearedMfaColumns()
			nullable["mfa_required"] = true
			nullable["updated_by"] = actor
			revoke = true
		}
	case "renew-codes":
		if a.enabled == nil {
			return invalid()
		}
		nullable = g.Map{"mfa_recovery_codes": "[]", "updated_by": actor}
	case "kick":
		revoke = true
	default:
		return denied()
	}
	var adminData, memberData any = u, m
	if nullable != nil {
		adminData, memberData = nullable, nullable
	}
	var err error
	if a.member {
		err = pgmodel.RequireOne(dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: a.tenant, Id: a.id}).Data(memberData).Update())
	} else {
		err = pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: a.tenant, Id: a.id}).Data(adminData).Update())
	}
	if err != nil || !revoke {
		return err
	}
	if a.member {
		if err = systemsession.BumpMemberSessionVersionTx(ctx, tx, a.tenant, a.id); err != nil {
			return err
		}
		tenancy.AfterCommit(ctx, func(ctx context.Context) { membersessions.Cleanup(ctx, a.tenant, a.id) })
	} else {
		if err = systemsession.BumpAdminSessionVersionTx(ctx, tx, a.tenant, a.id); err != nil {
			return err
		}
		tenancy.AfterCommit(ctx, func(ctx context.Context) { systemsession.CleanupAdminSessionCache(ctx, a.tenant, a.id) })
	}
	return nil
}

var onlineSvc = systemsession.New()
