package auth

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemcredential "vogo/internal/service/system/credential"
)

// UnlockScreen 锁屏解锁：由服务端核对当前账号的登录密码，浏览器不保存锁屏密码。
// 与修改密码一样先限流（两者共用一份计数）再领取密码校验名额，持有会话的人不能借锁屏接口爆破密码；
// 企业身份源账号没有本地密码，只能回登录页重新登录。
func (s *sAuth) UnlockScreen(ctx context.Context, password string) error {
	return verifyCurrentPassword(ctx, password, false)
}

// VerifyOperator 复核正在执行账号安全操作的人，与锁屏共用限流和密码校验名额。
// 本地密码账号必须输入当前登录密码；企业身份源账号没有本地密码，复核交给身份源登录，直接放行。
func (s *sAuth) VerifyOperator(ctx context.Context, password string) error {
	return verifyCurrentPassword(ctx, password, true)
}

func verifyCurrentPassword(ctx context.Context, password string, allowWithoutLocal bool) error {
	requestContext := bizctx.Current(ctx)
	tenantId, userId := requestContext.TenantID, requestContext.UserID
	attempt, err := systemcredential.CurrentPasswordRate(ctx, tenantId, userId)
	if err != nil {
		return err
	}
	defer attempt.Settle()
	release, err := systemcredential.LoginPasswordSlots.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var user entity.AdminUser
		if err := dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, password, identity_source_id, local_login_enabled").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			Scan(&user); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if user.Id == 0 {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		if !systemcredential.HasLocalPassword(user.IdentitySourceId, user.LocalLoginEnabled) {
			if allowWithoutLocal {
				return nil
			}
			return inputerror.Invalid("auth.unlock_no_local_password")
		}
		if allowWithoutLocal && password == "" {
			return inputerror.Invalid("auth.login_password_required")
		}
		if err := systemcredential.VerifyPassword(user.Password, password); err != nil {
			attempt.Fail()
			return inputerror.New(consts.CodePasswordWrong, "auth.password_incorrect")
		}
		return nil
	})
}
