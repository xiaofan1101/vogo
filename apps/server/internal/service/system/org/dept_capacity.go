package org

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/do"
)

// MaxTenantDepts 是单个租户未删除部门的上限，手工新建、身份源同步建的和停用的部门都计入。
// 部门列表和角色授权已按上级分批返回，但数据范围（DeptTreeIds）、补充部门展开和导入的部门匹配仍在内存里持有部门编号集合，
// 部门数有界才能让这些开销有界；取身份源单次同步的对象上限（directory.MaxObjects，2 万个），一个身份源的完整组织结构能放得下。
const MaxTenantDepts = 20000

// EnsureDeptCapacityTx 在会多出部门的写入（手工新建、身份源同步、回收站恢复）之后、提交之前检查租户的未删除部门数，
// 超过 MaxTenantDepts 时返回错误，调用方回滚整个事务。先取租户级事务锁再计数：并发的写入要等前一个事务提交后才计数，
// 计数时能看到对方已提交的部门，不会一起越过上限；锁随事务结束释放。
func EnsureDeptCapacityTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":dept-capacity"); err != nil {
		return err
	}
	count, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenantID}).Count()
	if err != nil {
		return err
	}
	if count > MaxTenantDepts {
		return inputerror.Invalid("dept.capacity_reached", i18n.Params{"max": MaxTenantDepts})
	}
	return nil
}
