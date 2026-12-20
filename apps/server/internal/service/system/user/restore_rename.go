package user

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
)

// 恢复租户备份时账号名和别的管理员撞上的管理员会被自动改名，并留下标记（restore_renamed_from 改名前的账号名、restore_renamed_at
// 改名时间，见 tenant/backup 的 restoreAdminRenamesTx），用户列表能按它筛出来、显示原账号名。标记在两种情况下清掉：
// 管理员在编辑里给这个账号起了新的账号名（Edit）；决定保留自动改的名字、已经通知到本人时，在列表里点「已处理」（MarkRestoreRenameHandled）。

// MarkRestoreRenameHandled 把一个账号恢复时的自动改名标记为已处理：清掉标记，账号名不变。和解除锁定一样要能管理这个账号
// （数据范围、平台超级管理员只能由平台超级管理员处理）；账号没有标记时照样成功，重复点不报错。
func (s *UserService) MarkRestoreRenameHandled(ctx context.Context, id int64) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, id); err != nil {
			return err
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRoleTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		if _, err = systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, requestContext.UserID, superRoleId, id); err != nil {
			return err
		}
		return clearRestoreRenameTx(ctx, tx, tenantId, id)
	})
}

// clearRestoreRenameTx 清掉账号恢复时的自动改名标记。
func clearRestoreRenameTx(ctx context.Context, tx gdb.TX, tenantId string, id int64) error {
	result, err := dao.AdminUser.Ctx(ctx).TX(tx).
		Where(do.AdminUser{Id: id, TenantId: tenantId}).
		Data(struct {
			RestoreRenamedFrom any   `orm:"restore_renamed_from"`
			RestoreRenamedAt   any   `orm:"restore_renamed_at"`
			UpdatedBy          int64 `orm:"updated_by"`
		}{UpdatedBy: bizctx.UserID(ctx)}).
		Update()
	return pgmodel.RequireAffected(result, err, 1, "user.not_found")
}
