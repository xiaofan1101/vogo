package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility"
)

// Each account creation writes its local personnel record in the same transaction.
// Organization assignment starts empty and never copies the account's permission department.
func CreateLocalEmployeeTx(ctx context.Context, tx gdb.TX, tenant string, userID int64) error {
	account, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: userID}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if account.IsEmpty() {
		return identityError("人员关联的账号不存在")
	}
	return dbmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Data(do.AdminEmployee{Id: utility.GenID(), TenantId: tenant, UserId: userID, PrimaryDeptId: 0, PrimaryMode: "pending", CreatedBy: bizctx.UserID(ctx)}).Insert())
}

// An explicit account binding is the only path that combines local personnel with
// a directory employee. It never matches people by name, phone, or email.
func bindEmployeeAccountTx(ctx context.Context, tx gdb.TX, employeeID, userID int64, newAccount bool) error {
	tenant := bizctx.TenantID(ctx)
	if employeeID == 0 {
		if newAccount {
			return CreateLocalEmployeeTx(ctx, tx, tenant, userID)
		}
		return nil // Login-only identity sources do not own personnel or organization data.
	}
	var target entity.AdminEmployee
	if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: employeeID, MergedIntoId: 0}).LockUpdate().Scan(&target); err != nil {
		return err
	}
	if target.Id == 0 || target.PrimaryIdentityId == 0 {
		return identityError("目录人员关联无效")
	}
	if target.UserId > 0 && target.UserId != userID {
		return identityError("该人员已关联其他后台账号")
	}
	if target.UserId == userID {
		return nil
	}
	if !newAccount {
		if err := requireEmployeeManager(ctx, tx); err != nil {
			return err
		}
		var local entity.AdminEmployee
		if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID, MergedIntoId: 0}).LockUpdate().Scan(&local); err != nil {
			return err
		}
		if local.Id == 0 {
			return identityError("账号缺少人员记录，无法建立关联")
		}
		if local.PrimaryIdentityId > 0 {
			return identityError("账号已关联其他目录人员，请先确认人员关联")
		}
		if err := dbmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: local.Id, Version: local.Version}).Data(do.AdminEmployee{UserId: gdb.Raw("NULL"), MergedIntoId: target.Id, Version: local.Version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update()); err != nil {
			return err
		}
	}
	return dbmodel.RequireOne(dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, Id: target.Id, Version: target.Version}).Data(do.AdminEmployee{UserId: userID, Version: target.Version + 1, UpdatedBy: bizctx.UserID(ctx)}).Update())
}

func ValidateEmployeeAccountRestoreTx(ctx context.Context, tx gdb.TX, userID int64) error {
	tenant := bizctx.TenantID(ctx)
	var employee entity.AdminEmployee
	if err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID, MergedIntoId: 0}).WhereNull("primary_identity_id").Scan(&employee); err != nil {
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
		return identityError("人员所属部门已删除或停用，请先恢复部门")
	}
	return nil
}

// A deleted local account has no independent personnel profile. Directory people
// survive account purges and can be provisioned again through explicit authorization.
func PurgeEmployeeAccountTx(ctx context.Context, tx gdb.TX, tenant string, userID int64) error {
	if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID}).WhereNull("primary_identity_id").Delete(); err != nil {
		return err
	}
	_, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: tenant, UserId: userID}).WhereNotNull("primary_identity_id").Data(do.AdminEmployee{UserId: gdb.Raw("NULL"), Version: gdb.Raw("version+1"), UpdatedBy: bizctx.UserID(ctx)}).Update()
	return err
}
