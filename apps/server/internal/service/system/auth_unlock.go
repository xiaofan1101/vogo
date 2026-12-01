package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/tenancy"
)

// UnlockScreen 锁屏解锁：由服务端核对当前账号的登录密码，浏览器不保存锁屏密码。
// 与修改密码一样先限流（两者共用一份计数）再领取密码校验名额，持有会话的人不能借锁屏接口爆破密码；
// 企业身份源账号没有本地密码，只能回登录页重新登录。
func (s *sAuth) UnlockScreen(ctx context.Context, password string) error {
	requestContext := bizctx.Current(ctx)
	tenantId, userId := requestContext.TenantID, requestContext.UserID
	if err := currentPasswordRate(ctx, tenantId, userId); err != nil {
		return err
	}
	release, err := loginPasswordSlots.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var user entity.AdminUser
		if err := dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, password, identity_source_id, local_login_enabled").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			Scan(&user); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if user.Id == 0 {
			return gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
		}
		if user.IdentitySourceId != 0 || !user.LocalLoginEnabled {
			return identityError("企业账号没有本地密码，请返回登录页重新登录")
		}
		if err := s.VerifyPassword(user.Password, password); err != nil {
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "登录密码不正确")
		}
		return nil
	})
}
