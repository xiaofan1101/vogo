package bizfixture

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// 后台账号、角色、部门的通用测试数据，供 service/system 各子包的测试共用。

// InsertScopedRole 在默认租户插入一个指定数据范围的启用角色，deptIds 是自定义范围的部门。
func InsertScopedRole(ctx context.Context, tx gdb.TX, scope int, deptIds ...int64) (int64, error) {
	id := snowflake.GenID()
	if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: id, TenantId: consts.DefaultTenantId, Name: "范围角色", Code: fmt.Sprintf("scope_role_%d", id), DataScope: scope, Status: 1}).Insert(); err != nil {
		return 0, err
	}
	for _, dept := range deptIds {
		if _, err := dao.AdminRoleDept.Ctx(ctx).TX(tx).Data(do.AdminRoleDept{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RoleId: id, DeptId: dept}).Insert(); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// SetRoleFieldPermissions 把角色的字段权限整体替换为 codes。
func SetRoleFieldPermissions(ctx context.Context, tx gdb.TX, roleId int64, codes ...string) error {
	_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId, TenantId: consts.DefaultTenantId}).Data(do.AdminRole{FieldPermissions: gjson.New(codes)}).Update()
	return err
}

// InsertGrantEffectUser 在默认租户插入一个启用的后台用户，挂到 deptId 并授予 roleIds。
func InsertGrantEffectUser(ctx context.Context, tx gdb.TX, deptId int64, roleIds ...int64) (int64, error) {
	id := snowflake.GenID()
	if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("grant_effect_%d", id), Password: "unusable-test-hash", RealName: "授权影响", Status: 1, DeptId: deptId}).Insert(); err != nil {
		return 0, err
	}
	for _, roleId := range roleIds {
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: id, RoleId: roleId}).Insert(); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// ActorRoleID 返回夹具操作人当前的角色 ID。
func ActorRoleID(ctx context.Context, tx gdb.TX, f Fixture) (int64, error) {
	value, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor}).Fields("role_id").Value()
	return value.Int64(), err
}

// InsertDeptTree 建一个顶级部门和它的一个下级部门。
func InsertDeptTree(ctx context.Context, tx gdb.TX) (parent, child int64, err error) {
	parent, child = snowflake.GenID(), snowflake.GenID()
	rows := []do.AdminDept{
		{Id: parent, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("范围上级%d", parent), Status: 1},
		{Id: child, TenantId: consts.DefaultTenantId, Pid: parent, Level: 2, TreePath: fmt.Sprintf("0/%d/", parent), Name: fmt.Sprintf("范围下级%d", child), Status: 1},
	}
	for _, row := range rows {
		if _, err = dao.AdminDept.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
			return 0, 0, err
		}
	}
	return parent, child, nil
}

// SetActorDept 把夹具操作人调到 deptId。
func SetActorDept(ctx context.Context, tx gdb.TX, f Fixture, deptId int64) error {
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: deptId}).Update()
	return err
}

// InsertRoleWithMenus 插入一个数据范围为 scope 的角色，并按权限码授予已有的按钮菜单。
func InsertRoleWithMenus(ctx context.Context, tx gdb.TX, scope int, codes ...string) (int64, error) {
	roleID, err := InsertScopedRole(ctx, tx, scope)
	if err != nil {
		return 0, err
	}
	for _, code := range codes {
		menuID, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Type: 3, AuthCode: code}).Fields("id").Value()
		if err != nil {
			return 0, err
		}
		if menuID.Int64() == 0 {
			return 0, gerror.Newf("menu %s is missing", code)
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RoleId: roleID, MenuId: menuID.Int64()}).Insert(); err != nil {
			return 0, err
		}
	}
	return roleID, nil
}

// LoginContextFromIP 返回带租户和随机测试 IP 的请求上下文，用于登录限流、验证码类测试。
func LoginContextFromIP(tenantID string) context.Context {
	id := snowflake.GenID()
	return bizctx.WithValues(context.Background(), bizctx.Values{
		TenantID: tenantID,
		ClientIP: fmt.Sprintf("203.0.%d.%d", id%250, id/250%250),
	})
}

// DeleteLoginAlertNotices 删除测试账号收到的异常登录提醒；测试结束时硬删账号的用例要一并删掉，否则留下孤儿收件记录。
func DeleteLoginAlertNotices(ctx context.Context, tenantID string, userID int64) error {
	if _, err := g.DB().Exec(ctx, `DELETE FROM shared.admin_notice n USING shared.admin_notice_recipient r
		WHERE r.tenant_id=n.tenant_id AND r.notice_id=n.id AND r.tenant_id=$1 AND r.user_id=$2 AND n.source_key LIKE 'login-alert:%'`, tenantID, userID); err != nil {
		return err
	}
	_, err := g.DB().Exec(ctx, `DELETE FROM shared.admin_notice_recipient r WHERE r.tenant_id=$1 AND r.user_id=$2
		AND NOT EXISTS (SELECT 1 FROM shared.admin_notice n WHERE n.tenant_id=r.tenant_id AND n.id=r.notice_id)`, tenantID, userID)
	return err
}

// InsertGalleryActor 直接提交一个默认测试账号到 tenant，测试结束时删除；用于需要已提交数据的测试。
func InsertGalleryActor(t *testing.T, tenant string) int64 {
	t.Helper()
	id := snowflake.GenID()
	ct := CommittedTenant{ID: tenant}
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		return pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: id, TenantId: tenant,
			Username: fmt.Sprintf("gallery_actor_%d", id), Password: "unusable-test-hash", RealName: "图库管理员", Status: consts.StatusEnabled}).Insert())
	})
	t.Cleanup(func() {
		ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: tenant, Id: id}).Delete()
			return err
		})
	})
	return id
}

// InsertTestAttachment 在默认租户插入一条指向不存在文件的附件记录。
func InsertTestAttachment(ctx context.Context, tx gdb.TX, createdBy int64, name, ext string) (int64, error) {
	id := snowflake.GenID()
	_, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{
		Id: id, TenantId: consts.DefaultTenantId, Name: name, Url: "", Size: 10, Ext: ext,
		MimeType: "image/png", Driver: "local", Path: "/nonexistent/" + name, CreatedBy: createdBy,
	}).Insert()
	return id, err
}

// BuiltinPlatformAdminRoleID 返回默认租户内置平台管理员角色的 ID。
func BuiltinPlatformAdminRoleID(ctx context.Context, tx gdb.TX) (int64, error) {
	value, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformAdmin}).Fields("id").Value()
	if err != nil {
		return 0, err
	}
	if value.Int64() == 0 {
		return 0, gerror.New("integration database needs the default admin role")
	}
	return value.Int64(), nil
}

// FindDeptByName 在部门树里按名称找部门，找不到返回 nil。
func FindDeptByName(items []model.DeptItem, name string) *model.DeptItem {
	for i := range items {
		if items[i].Name == name {
			return &items[i]
		}
		if found := FindDeptByName(items[i].Children, name); found != nil {
			return found
		}
	}
	return nil
}

// HoursFromNow 返回距现在 hours 小时的时刻，负数表示过去。
func HoursFromNow(hours int) *gtime.Time {
	return gtime.New(time.Now().Add(time.Duration(hours) * time.Hour))
}

// SetRoleValidity 直接改角色的生效、失效时间，nil 表示不限。
func SetRoleValidity(ctx context.Context, tx gdb.TX, roleId int64, validFrom, validUntil *gtime.Time) error {
	_, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{Id: roleId}).Data(struct {
		ValidFrom  any `orm:"valid_from"`
		ValidUntil any `orm:"valid_until"`
	}{ValidFrom: validFrom, ValidUntil: validUntil}).Update()
	return err
}
