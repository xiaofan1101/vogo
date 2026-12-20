package user

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
	systemaccess "vogo/internal/service/system/access"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/snowflake"
)

// AccountSecurityNotifier 给后台账号发送账号安全相关的站内消息。system 不能直接依赖站内消息模块（会循环引用），
// 由站内消息模块在启动时注册；sourceKey 是这次事件的唯一键。
type AccountSecurityNotifier func(ctx context.Context, tenantId string, userId int64, sourceKey string, text inbox.SystemText) error

var RegisteredAccountSecurityNotifier AccountSecurityNotifier

// RegisterAccountSecurityNotifier 只允许注册一次；未注册时只写日志，不影响重置本身。
func RegisterAccountSecurityNotifier(notifier AccountSecurityNotifier) {
	if notifier == nil || RegisteredAccountSecurityNotifier != nil {
		panic("invalid account security notifier registration")
	}
	RegisteredAccountSecurityNotifier = notifier
}

// AccountMfaResetNotice 是管理员重置二次验证后发给本人的站内信。
var AccountMfaResetNotice = inbox.SystemText{TitleKey: "inbox.account_mfa_reset_title", ContentKey: "inbox.account_mfa_reset_content"}

// ResetMfa 是用户管理里的「重置二次验证」：与重置密码相同的租户、数据范围和可管理检查，不能重置自己的。
func (s *UserService) ResetMfa(ctx context.Context, id int64, operatorCode string) error {
	requestContext := bizctx.Current(ctx)
	tenantId, actorId := requestContext.TenantID, requestContext.UserID
	if id == actorId {
		return inputerror.Invalid("auth.mfa_reset_self")
	}
	checked, err := CheckUserMfaReset(ctx, tenantId, id, func(ctx context.Context, tx gdb.TX) error {
		return systemaccess.CheckUserDataScopeAccessTx(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	if err = protection.VerifyOperatorCode(ctx, operatorCode); err != nil {
		return err
	}
	reset := false
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, id); err != nil {
			return err
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRoleTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		if _, err = systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, actorId, superRoleId, id); err != nil {
			return err
		}
		reset, err = ResetUserMfaTx(ctx, tx, tenantId, id, checked)
		if err != nil {
			return err
		}
		if !reset {
			return inputerror.Invalid("auth.mfa_reset_not_enabled")
		}
		return nil
	})
	if err != nil {
		return err
	}
	afterUserMfaReset(ctx, tenantId, id)
	return nil
}

// CheckUserMfaReset 只读目标账号。跨租户重置由平台入口授权，同租户还要检查操作人的数据范围。
// 读事务结束后才访问 KMS，没数据时跳过探测，写事务仍需复查。
func CheckUserMfaReset(ctx context.Context, tenantID string, id int64, authorize func(context.Context, gdb.TX) error) (bool, error) {
	var hasData bool
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := authorize(ctx, tx); err != nil {
			return err
		}
		state, err := systemcredential.ReadAccountMfaStateTx(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		hasData = state.HasMfaData()
		return nil
	})
	if err != nil || !hasData {
		return false, err
	}
	if err = systemconfig.CheckMfaRequirement(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// ResetUserMfaTx 在调用方的租户事务里清空二次验证并提升会话版本（令牌随之失效）；返回账号原来是否有二次验证数据。
// 提交后调用方还要清理会话缓存并通知本人。若预读时为空、加锁后出现新绑定，则整笔拒绝。
func ResetUserMfaTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, checked bool) (bool, error) {
	state, err := systemcredential.LoadAccountMfaStateTx(ctx, tx, tenantId, userId)
	if err != nil {
		return false, err
	}
	if !state.HasMfaData() {
		return false, nil
	}
	if !checked {
		return false, inputerror.Invalid("auth.mfa_not_supported")
	}
	result, err := dao.AdminUser.Ctx(ctx).TX(tx).
		Where(do.AdminUser{TenantId: tenantId, Id: userId}).
		Data(systemcredential.ClearedAccountMfaColumns()).Update()
	if err != nil {
		return false, err
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return false, err
		}
		return false, inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	return true, systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, userId)
}

// afterUserMfaReset 重置提交后清理会话缓存、写安全日志并通知本人；通知失败只记日志，重置已经生效。
func afterUserMfaReset(ctx context.Context, tenantId string, userId int64) {
	systemsession.CleanupAdminSessionCache(ctx, tenantId, userId)
	g.Log().Infof(ctx, "后台账号二次验证已重置 tenant=%s user=%d operator=%d", tenantId, userId, bizctx.UserID(ctx))
	if RegisteredAccountSecurityNotifier == nil {
		g.Log().Warningf(ctx, "站内消息未就绪，未通知二次验证重置 tenant=%s user=%d", tenantId, userId)
		return
	}
	sourceKey := "account-mfa-reset:" + strconv.FormatInt(userId, 10) + ":" + strconv.FormatInt(snowflake.GenID(), 10)
	if err := RegisteredAccountSecurityNotifier(ctx, tenantId, userId, sourceKey, AccountMfaResetNotice); err != nil {
		g.Log().Warningf(ctx, "发送二次验证重置通知失败 tenant=%s user=%d error=%s", tenantId, userId, safelog.DiagnosticError(err))
	}
}
