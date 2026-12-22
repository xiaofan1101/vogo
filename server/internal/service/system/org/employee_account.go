package org

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	"vogo/utility/snowflake"
)

// CreateLocalEmployeeTx 在创建账号的同一事务里写入本地人员记录。
// 本地账号只有一个部门：账号的部门就是人员的主部门，未选部门时为未分配。
func CreateLocalEmployeeTx(ctx context.Context, tx gdb.TX, tenant string, userID int64) error {
	account, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("id,dept_id").LockUpdate().One()
	if err != nil {
		return err
	}
	if account.IsEmpty() {
		return inputerror.Invalid("employee.account_not_found")
	}
	deptID := account["dept_id"].Int64()
	if err := ensureLocalEmployeeDeptTx(ctx, tx, tenant, deptID); err != nil {
		return err
	}
	return pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: snowflake.GenID(), TenantId: tenant, UserId: userID, PrimaryDeptId: deptID, PrimaryMode: localEmployeePrimaryMode(deptID), CreatedBy: bizctx.UserID(ctx)}).Insert())
}

// SyncLocalEmployeeDeptTx 本地账号换部门时人员主部门随之调整；目录人员的主部门来自任职关系，不受影响。
func SyncLocalEmployeeDeptTx(ctx context.Context, tx gdb.TX, tenant string, userID, deptID int64) error {
	local, err := dao.AdminEmployee.Ctx(ctx).TX(tx).
		Where(do.AdminEmployee{TenantId: tenant, UserId: userID, MergedIntoId: 0}).WhereNull("primary_identity_id").
		Fields("id").LockUpdate().Value()
	if err != nil {
		return err
	}
	if local.Int64() == 0 {
		return nil
	}
	if err := ensureLocalEmployeeDeptTx(ctx, tx, tenant, deptID); err != nil {
		return err
	}
	return pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: local.Int64()}).
		Data(do.AdminEmployee{PrimaryDeptId: deptID, PrimaryMode: localEmployeePrimaryMode(deptID), Version: gdb.Raw("version+1"), UpdatedBy: bizctx.UserID(ctx)}).
		Update())
}

// ensureLocalEmployeeDeptTx 本地人员只能归属启用的本地部门；0 表示未分配。
func ensureLocalEmployeeDeptTx(ctx context.Context, tx gdb.TX, tenant string, deptID int64) error {
	if deptID == 0 {
		return nil
	}
	var dept entity.AdminDept
	if err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: deptID}).Fields("id,status,identity_source_id").LockUpdate().Scan(&dept); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if dept.Id == 0 || dept.Status != 1 || dept.IdentitySourceId != 0 {
		return inputerror.Invalid("employee.local_dept_required")
	}
	return nil
}

// EnsureAccountDeptChangeAllowedTx 在部门管理里修改本地账号的部门，与用户编辑同样授权：
// 字段权限允许修改账号部门；账号是内置管理员时，操作人也必须有权管理该级别的管理员。
// 数据范围已由人员管理要求的全部部门范围覆盖。
func EnsureAccountDeptChangeAllowedTx(ctx context.Context, tx gdb.TX, tenant string, userID int64) error {
	permissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return err
	}
	if err := systemaccess.EnsureFieldWritable(permissions, "system:user", "deptId", true); err != nil {
		return err
	}
	superRoleId, err := systemguard.LockPlatformSuperAdminRole(ctx, tenant)
	if err != nil {
		return err
	}
	_, err = systemguard.EnsureAccountManageableTx(ctx, tx, tenant, bizctx.UserID(ctx), superRoleId, userID)
	return err
}

func localEmployeePrimaryMode(deptID int64) string {
	if deptID > 0 {
		return "manual"
	}
	return "pending"
}

// An explicit account binding is the only path that combines local personnel with
// a directory employee. It never matches people by name, phone, or email.
func BindEmployeeAccountTx(ctx context.Context, tx gdb.TX, employeeID, userID int64, newAccount bool) error {
	tenant := bizctx.TenantID(ctx)
	if employeeID == 0 {
		if newAccount {
			return CreateLocalEmployeeTx(ctx, tx, tenant, userID)
		}
		return nil // Login-only identity sources do not own personnel or organization data.
	}
	var target entity.AdminEmployee
	if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: employeeID, MergedIntoId: 0}).LockUpdate().Scan(&target); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if target.Id == 0 || target.PrimaryIdentityId == 0 {
		return inputerror.Invalid("employee.directory_link_invalid")
	}
	if target.UserId > 0 && target.UserId != userID {
		return inputerror.Invalid("employee.linked_other_account")
	}
	if target.UserId == userID {
		return nil
	}
	if !newAccount {
		if err := requireEmployeeManager(ctx, tx); err != nil {
			return err
		}
		var local entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID, MergedIntoId: 0}).LockUpdate().Scan(&local); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if local.Id == 0 {
			return inputerror.Invalid("employee.account_missing_person")
		}
		if local.PrimaryIdentityId > 0 {
			return inputerror.Invalid("employee.account_linked_other")
		}
		if err := pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: local.Id, Version: local.Version}).Data(do.AdminEmployee{UserId: gdb.Raw("NULL"), MergedIntoId: target.Id, Version: local.Version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
	}
	return pgmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: target.Id, Version: target.Version}).Data(do.AdminEmployee{UserId: userID, Version: target.Version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update())
}

func ValidateEmployeeAccountRestoreTx(ctx context.Context, tx gdb.TX, userID int64) error {
	tenant := bizctx.TenantID(ctx)
	var employee entity.AdminEmployee
	if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID, MergedIntoId: 0}).WhereNull("primary_identity_id").Scan(&employee); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if employee.Id == 0 || employee.PrimaryDeptId == 0 {
		return nil
	}
	dept, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: employee.PrimaryDeptId, Status: 1}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if dept.IsEmpty() {
		return inputerror.Invalid("employee.dept_unavailable")
	}
	return nil
}

// A deleted local account has no independent personnel profile. Directory people
// survive account purges and can be provisioned again through explicit authorization.
func PurgeEmployeeAccountTx(ctx context.Context, tx gdb.TX, tenant string, userID int64) error {
	local, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID}).WhereNull("primary_identity_id").Fields("id").LockUpdate().Array()
	if err != nil {
		return err
	}
	for _, id := range local {
		if err := relations.ValidateDeletedDataReferences(ctx, tx, "admin_employee", id.Int64(), false); err != nil {
			return err
		}
	}
	if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID}).WhereNull("primary_identity_id").Delete(); err != nil {
		return err
	}
	_, err = dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID}).WhereNotNull("primary_identity_id").Data(do.AdminEmployee{UserId: gdb.Raw("NULL"), Version: gdb.Raw("version+1"), UpdatedBy: bizctx.UserID(ctx)}).Update()
	return err
}
