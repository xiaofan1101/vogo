package system

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/security/safelog"
	"vogo/internal/tenancy"
	"vogo/utility"
)

// AccountSecurityNotifier 给后台账号发送账号安全相关的站内消息。system 不能直接依赖站内消息模块（会循环引用），
// 由站内消息模块在启动时注册；sourceKey 是这次事件的唯一键。
type AccountSecurityNotifier func(ctx context.Context, tenantId string, userId int64, sourceKey, title, content string) error

var accountSecurityNotifier AccountSecurityNotifier

// RegisterAccountSecurityNotifier 只允许注册一次；未注册时只写日志，不影响重置本身。
func RegisterAccountSecurityNotifier(notifier AccountSecurityNotifier) {
	if notifier == nil || accountSecurityNotifier != nil {
		panic("invalid account security notifier registration")
	}
	accountSecurityNotifier = notifier
}

const (
	accountMfaResetNoticeTitle   = "你的二次验证已被重置"
	accountMfaResetNoticeContent = "管理员重置了你的二次验证，原验证器和恢复码已失效，所有登录会话已退出。重新登录后请尽快在「个人中心 - 账号安全」重新绑定；如非本人知情，请立即联系管理员。"
)

// ResetMfa 是用户管理里的「重置二次验证」：与重置密码相同的租户、数据范围和可管理检查，不能重置自己的。
func (s *sUser) ResetMfa(ctx context.Context, id int64) error {
	requestContext := bizctx.Current(ctx)
	tenantId, actorId := requestContext.TenantID, requestContext.UserID
	if id == actorId {
		return inputerror.Invalid("不能重置自己的二次验证，请在个人中心关闭后重新绑定")
	}
	reset := false
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := checkUserDataScopeAccessTx(ctx, tx, id); err != nil {
			return err
		}
		superRoleId, err := LockPlatformSuperAdminRoleTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		if _, err = ensureAccountManageableTx(ctx, tx, tenantId, actorId, superRoleId, id); err != nil {
			return err
		}
		reset, err = ResetUserMfaTx(ctx, tx, tenantId, id)
		if err != nil {
			return err
		}
		if !reset {
			return inputerror.Invalid("该账号没有开启二次验证，无需重置")
		}
		return nil
	})
	if err != nil {
		return err
	}
	afterUserMfaReset(ctx, tenantId, id)
	return nil
}

// ResetUserMfa 清空账号的二次验证（密钥、恢复码、防重放记录），撤销账号的全部会话并发送站内消息。
// 不检查操作人权限，调用方（如平台重置租户管理员）负责授权；账号没有二次验证时什么也不做并返回 nil。
func ResetUserMfa(ctx context.Context, tenantId string, userId int64) error {
	reset := false
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		reset, err = ResetUserMfaTx(ctx, tx, tenantId, userId)
		return err
	})
	if err != nil || !reset {
		return err
	}
	afterUserMfaReset(ctx, tenantId, userId)
	return nil
}

// ResetUserMfaTx 在调用方的租户事务里清空二次验证并提升会话版本（令牌随之失效）；返回账号原来是否有二次验证数据。
// 提交后调用方还要清理会话缓存并通知本人，ResetUserMfa 已包含这两步。
func ResetUserMfaTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (bool, error) {
	state, err := loadAccountMfaStateTx(ctx, tx, tenantId, userId)
	if err != nil {
		return false, err
	}
	if state.MfaSecret == "" && state.MfaEnabledAt == nil && len(state.recoveryHashes()) == 0 {
		return false, nil
	}
	result, err := dao.AdminUser.Ctx(ctx).TX(tx).
		Where(do.AdminUser{TenantId: tenantId, Id: userId}).
		Data(clearedAccountMfaColumns()).Update()
	if err != nil {
		return false, err
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return false, err
		}
		return false, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}
	return true, BumpAdminSessionVersionTx(ctx, tx, tenantId, userId)
}

// afterUserMfaReset 重置提交后清理会话缓存、写安全日志并通知本人；通知失败只记日志，重置已经生效。
func afterUserMfaReset(ctx context.Context, tenantId string, userId int64) {
	CleanupAdminSessionCache(ctx, tenantId, userId)
	g.Log().Infof(ctx, "后台账号二次验证已重置 tenant=%s user=%d operator=%d", tenantId, userId, bizctx.UserID(ctx))
	if accountSecurityNotifier == nil {
		g.Log().Warningf(ctx, "站内消息未就绪，未通知二次验证重置 tenant=%s user=%d", tenantId, userId)
		return
	}
	sourceKey := "account-mfa-reset:" + strconv.FormatInt(userId, 10) + ":" + strconv.FormatInt(utility.GenID(), 10)
	if err := accountSecurityNotifier(ctx, tenantId, userId, sourceKey, accountMfaResetNoticeTitle, accountMfaResetNoticeContent); err != nil {
		g.Log().Warningf(ctx, "发送二次验证重置通知失败 tenant=%s user=%d error=%s", tenantId, userId, safelog.DiagnosticError(err))
	}
}
