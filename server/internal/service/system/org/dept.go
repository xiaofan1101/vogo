package org

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type DeptService struct{}

func NewDeptService() *DeptService { return &DeptService{} }

// 字段守卫比对字段前调用的服务层数据范围检查（见 fieldpolicy.RecordAccess），由拥有资源的包登记。
func init() {
	fieldpolicy.RegisterRecordAccess("system:dept", fieldpolicy.Int64RecordAccess(func(ctx context.Context, _ gdb.TX, id int64) error {
		return systemaccess.CheckDeptDataScopeAccess(ctx, id)
	}))
}

// visibleDeptLeadersTx 返回负责人中位于操作人数据范围内的账号；全部数据范围不过滤。
func visibleDeptLeadersTx(ctx context.Context, tx gdb.TX, tenantId string, scope systemaccess.DataScopeContext, leaderIds []int64) (map[int64]bool, error) {
	leaderIds = batchids.UniqueInt64s(leaderIds)
	visible := make(map[int64]bool, len(leaderIds))
	if scope.Scope == systemaccess.DataScopeAll {
		for _, id := range leaderIds {
			visible[id] = true
		}
		return visible, nil
	}
	if len(leaderIds) == 0 {
		return visible, nil
	}
	model := dao.AdminUser.Ctx(ctx).TX(tx).As("u").Where("u.tenant_id", tenantId).WhereIn("u.id", leaderIds)
	values, err := systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{Alias: "u", UserIdColumn: "id", DeptIdColumn: "dept_id"}, scope).
		Fields("u.id").Array()
	if err != nil {
		return nil, err
	}
	for _, value := range values {
		visible[value.Int64()] = true
	}
	return visible, nil
}

// ScopedVisibleDeptIds 数据范围受限时能看到的部门：范围内的部门加上自己所在的部门；不补范围外的上级，
// 上级不可见的部门作为树的根返回。全部数据范围不经过这里。
func ScopedVisibleDeptIds(scope systemaccess.DataScopeContext) []int64 {
	if scope.DeptId > 0 {
		return systemaccess.MergeDataScopeDeptIds([]int64{scope.DeptId}, scope.DeptTreeIds)
	}
	return scope.DeptTreeIds
}

// ensureTopLevelDeptManageableTx 顶级部门不在任何部门的数据范围之内，只有全部数据范围的人能新建顶级部门
// 或把部门移到顶级；已经在顶级的部门照常按自身的数据范围修改。
func ensureTopLevelDeptManageableTx(ctx context.Context, tx gdb.TX, tenantId string, deptId int64) error {
	if deptId > 0 {
		pid, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: deptId, TenantId: tenantId}).Fields("pid").Value()
		if err != nil {
			return err
		}
		if pid.Int64() == 0 {
			return nil
		}
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return err
	}
	if scope.Scope == systemaccess.DataScopeAll {
		return nil
	}
	return inputerror.New(consts.CodeNoPermission, "dept.top_level_requires_all")
}

// ensureDeptSubtreeManageable 移动部门会带上全部下级，下级都要在操作人范围内；
// 否则把部门移到补充部门下，就会把范围外的下级带进自己的数据范围。
func ensureDeptSubtreeManageable(ctx context.Context, deptId int64) error {
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil || scope.Scope == systemaccess.DataScopeAll {
		return err
	}
	return systemaccess.EnsureDeptTreesInScope(ctx, scope, []int64{deptId})
}

// Create 新增部门
func (s *DeptService) Create(ctx context.Context, req *model.DeptCreateInput) error {
	// 只有 0 表示顶级；负数会同时跳过顶级部门和上级部门的权限检查。
	if req.Pid < 0 {
		return inputerror.Invalid("dept.parent_invalid")
	}
	return tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "admin_dept"); lockErr != nil {
			return lockErr
		}

		requestContext := bizctx.Current(ctx)
		tenantId := requestContext.TenantID
		userId := requestContext.UserID

		if req.Pid > 0 {
			if err := EnsureManualDeptTx(ctx, tx, tenantId, req.Pid); err != nil {
				return err
			}
		}

		// 新建的部门排在同级末尾。
		position, positionErr := pgmodel.ManualOrder(dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenantId, Pid: req.Pid}), nil, true, 0)
		if positionErr != nil {
			return positionErr
		}
		if req.Pid == 0 {
			if err := ensureTopLevelDeptManageableTx(ctx, tx, tenantId, int64(0)); err != nil {
				return err
			}
		}
		if err := ensureDeptLeaderTx(ctx, tx, tenantId, int64(0), req.LeaderUserId); err != nil {
			return err
		}
		// 计算 level 和 tree_path
		level := 1
		treePath := "0/"
		if req.Pid > 0 {
			// 在某个部门下新建，要有这个上级部门的数据权限。
			if err := systemaccess.CheckDeptDataScopeAccess(ctx, req.Pid); err != nil {
				return err
			}
			var parent struct {
				Level    int    `json:"level"`
				TreePath string `json:"tree_path"`
			}
			if err := dao.AdminDept.Ctx(ctx).TX(tx).
				Fields("level, tree_path").LockUpdate().
				Where(do.AdminDept{Id: req.Pid, TenantId: tenantId}).
				Scan(&parent); err != nil {
				if pgmodel.IsNoRows(err) {
					return inputerror.New(consts.CodeParamInvalid, "dept.parent_not_found")
				}
				return err
			}

			level = parent.Level + 1
			treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
		}

		// 创建
		id := snowflake.GenID()
		_, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{
			Id:           id,
			TenantId:     tenantId,
			Pid:          req.Pid,
			Level:        level,
			TreePath:     treePath,
			Name:         req.Name,
			LeaderUserId: req.LeaderUserId,
			Status:       req.Status,
			Sort:         position,
			Remark:       req.Remark,
			CreatedBy:    userId,
		}).Insert()
		if err != nil {
			return err
		}
		return EnsureDeptCapacityTx(ctx, tx, tenantId)
	})
}

// Update 修改部门
func (s *DeptService) Update(ctx context.Context, req *model.DeptUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	// 只有 0 表示顶级；负数会同时跳过顶级部门和上级部门的权限检查。
	if req.Pid < 0 {
		return inputerror.Invalid("dept.parent_invalid")
	}
	return tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "admin_dept"); lockErr != nil {
			return lockErr
		}

		requestContext := bizctx.Current(ctx)
		tenantId := requestContext.TenantID
		userId := requestContext.UserID

		if err := EnsureManualDeptTx(ctx, tx, tenantId, req.Id); err != nil {
			return err
		}

		if req.Pid > 0 {
			if err := EnsureManualDeptTx(ctx, tx, tenantId, req.Pid); err != nil {
				return err
			}
		}
		if req.Id == req.Pid {
			return inputerror.Invalid("dept.move_into_self")
		}
		// 上级没变时只是修改部门信息，不需要上级部门的数据权限。
		moved := true

		currentPid, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: req.Id, TenantId: tenantId}).Fields("pid").Value()
		if err != nil {
			return err
		}
		moved = currentPid.Int64() != req.Pid

		position, positionErr := pgmodel.ManualOrder(dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenantId, Pid: req.Pid}), nil, moved, 0)
		if positionErr != nil {
			return positionErr
		}
		if req.Pid == 0 {
			if err := ensureTopLevelDeptManageableTx(ctx, tx, tenantId, req.Id); err != nil {
				return err
			}
		}
		if err := ensureDeptLeaderTx(ctx, tx, tenantId, req.Id, req.LeaderUserId); err != nil {
			return err
		}
		// 计算 level 和 tree_path
		level := 1
		treePath := "0/"
		if req.Pid > 0 {
			if moved {
				if err := systemaccess.CheckDeptDataScopeAccess(ctx, req.Pid); err != nil {
					return err
				}
			}
			var parent struct {
				Level    int    `json:"level"`
				TreePath string `json:"tree_path"`
			}
			if err := dao.AdminDept.Ctx(ctx).TX(tx).
				Fields("level, tree_path").LockUpdate().
				Where(do.AdminDept{Id: req.Pid, TenantId: tenantId}).
				Scan(&parent); err != nil {
				if pgmodel.IsNoRows(err) {
					return inputerror.New(consts.CodeParamInvalid, "dept.parent_not_found")
				}
				return err
			}
			if strings.Contains(parent.TreePath, fmt.Sprintf("/%d/", req.Id)) {
				return inputerror.Invalid("dept.move_into_self")
			}
			level = parent.Level + 1
			treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
		}

		if err := systemaccess.CheckDeptDataScopeAccess(ctx, req.Id); err != nil {
			return err
		}
		if moved {
			if err := ensureDeptSubtreeManageable(ctx, req.Id); err != nil {
				return err
			}
		}
		var before struct {
			TreePath string `json:"tree_path"`
			Level    int    `json:"level"`
			Name     string `json:"name"`
		}
		if err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: req.Id, TenantId: tenantId}).Fields("tree_path,level,name").LockUpdate().Scan(&before); err != nil {
			return err
		}
		oldPrefix := fmt.Sprintf("%s%d/", before.TreePath, req.Id)
		newPrefix := fmt.Sprintf("%s%d/", treePath, req.Id)
		if oldPrefix != newPrefix {
			// 起始位置要写明 ::int：不写时 PostgreSQL 把参数当成正则表达式，匹配不到就把下级的路径写成 NULL。
			if _, err := tx.ExecContext(ctx, `UPDATE admin_dept SET tree_path=$1 || substring(tree_path from $2::int),level=level+$3,updated_by=$4,updated_at=NOW() WHERE tenant_id=$5 AND tree_path LIKE $6 AND deleted_at IS NULL`, newPrefix, len(oldPrefix)+1, level-before.Level, userId, tenantId, oldPrefix+"%"); err != nil {
				return err
			}
		}
		_, err = dao.AdminDept.Ctx(ctx).TX(tx).
			Where(do.AdminDept{Id: req.Id, TenantId: tenantId}).
			Data(do.AdminDept{
				Pid:          req.Pid,
				Level:        level,
				TreePath:     treePath,
				Name:         i18n.KeepSeedKey(before.Name, req.Name),
				LeaderUserId: req.LeaderUserId,
				Status:       req.Status,
				Sort:         position,
				Remark:       req.Remark,
				UpdatedBy:    userId,
			}).
			Update()
		return err
	})
}

// ensureDeptLeaderTx 确认负责人是本租户未删除的用户；0 表示不指定负责人。部门列表会显示负责人的姓名，
// 新设或更换的负责人还必须在操作人的数据范围内；修改部门时负责人没变，不重新检查数据范围。
func ensureDeptLeaderTx(ctx context.Context, tx gdb.TX, tenantId string, deptId, leaderUserId int64) error {
	if leaderUserId == 0 {
		return nil
	}
	// 共享锁保持到提交：同时删除该用户的事务会等待，并在之后看到他已是负责人。
	leader, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: leaderUserId, TenantId: tenantId}).Fields("id").Lock(gdb.LockForShare).Value()
	if err != nil {
		return err
	}
	if leader.Int64() == 0 {
		return inputerror.Invalid("dept.leader_not_found")
	}
	if deptId > 0 {
		current, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: deptId, TenantId: tenantId}).Fields("leader_user_id").Value()
		if err != nil {
			return err
		}
		if current.Int64() == leaderUserId {
			return nil
		}
	}
	return systemaccess.CheckUserDataScopeAccessTx(ctx, tx, leaderUserId)
}

// EnsureNotDeptLeaderTx 阻止删除仍担任部门负责人的用户，避免部门指向已删除的账号。
func EnsureNotDeptLeaderTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) error {
	count, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenantId, LeaderUserId: userId}).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("dept.user_is_leader")
	}
	return nil
}

// Delete 删除部门
func (s *DeptService) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantID, actor := requestContext.TenantID, requestContext.UserID
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if lockErr := pgmodel.LockTreeChange(ctx, tx, bizctx.TenantIDOrDefault(ctx), "admin_dept"); lockErr != nil {
			return lockErr
		}

		for _, id := range ids {
			if err := EnsureManualDeptTx(ctx, tx, tenantID, id); err != nil {
				return err
			}
			if err := systemaccess.CheckDeptDataScopeAccess(ctx, id); err != nil {
				return err
			}
			row, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: id, TenantId: tenantID}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return inputerror.Invalid("dept.not_found_or_deleted")
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "admin_dept", id, true); err != nil {
				return err
			}
			count, err := dao.AdminEmployee.Ctx(ctx).TX(tx).As("e").InnerJoin("admin_user u", "u.tenant_id=e.tenant_id AND u.id=e.user_id AND u.deleted_at IS NULL").Where("e.tenant_id", tenantID).Where("e.primary_dept_id", id).WhereNull("e.primary_identity_id").Where("e.merged_into_id", 0).Count()
			if err != nil {
				return err
			}
			if count > 0 {
				return inputerror.Invalid("dept.has_local_people")
			}
			for _, table := range []string{"admin_identity_org_unit", "admin_employee_department"} {
				n, err := tx.Model(table).Where("tenant_id", tenantID).Where("dept_id", id).Where("status", "active").Count()
				if err != nil {
					return err
				}
				if n > 0 {
					return inputerror.Invalid("dept.has_source_links")
				}
			}
		}
		// 按删除前的树验证整批。子部门 ID 较小时，先删除子部门会让父部门错误地通过空部门检查。
		for _, id := range ids {
			batchID := snowflake.GenID()
			if err := relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantID, "admin_dept", id, actor, batchID); err != nil {
				return err
			}
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: id, TenantId: tenantID}).Data(do.AdminDept{DeletedBy: actor, DeleteBatchId: batchID}).Update(); err != nil {
				return err
			}
			result, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: id, TenantId: tenantID}).Delete()
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n != 1 {
				return inputerror.Invalid("dept.status_changed")
			}
		}
		return nil
	})
}

// SetStatus 修改部门状态
func (s *DeptService) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "dept.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	return tenancy.WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := systemaccess.CheckDeptDataScopeAccess(ctx, id); err != nil {
				return err
			}
			if err := EnsureManualDeptTx(ctx, tx, bizctx.TenantID(ctx), id); err != nil {
				return err
			}
		}
		result, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: bizctx.TenantID(ctx)}).WhereIn("id", ids).Data(do.AdminDept{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != int64(len(ids)) {
			return inputerror.Invalid("dept.some_not_found")
		}
		return nil
	})
}

// Source-owned structure is changed by validated directory snapshots only.
func EnsureManualDeptTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	var row struct {
		Id               int64
		IdentitySourceId int64 `json:"identity_source_id"`
	}
	if err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Id: id}).Fields("id,identity_source_id").LockUpdate().Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if row.Id == 0 {
		return inputerror.Invalid("dept.not_found")
	}
	if row.IdentitySourceId != 0 {
		return inputerror.Invalid("dept.synced_from_identity_source")
	}
	return nil
}

// Sort 只允许完整、可编辑的同级记录重排。
func (s *DeptService) Sort(ctx context.Context, pid int64, original, ids []int64) error {
	if !fieldpolicy.CanEdit(ctx, "system:dept", "sort") {
		return fieldpolicy.Denied()
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {

		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		if scope.Scope != systemaccess.DataScopeAll {
			return fieldpolicy.Denied()
		}
		check := func(row gdb.Record) error {
			if row["identity_source_id"].Int64() != 0 {
				return fieldpolicy.Denied()
			}
			return nil
		}
		siblings := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: tenant, Pid: pid}).Fields("id,sort,identity_source_id")
		return pgmodel.Reorder(ctx, tx, tenant, "admin_dept", pid, original, ids, siblings, check, func(id int64, position int) error {
			result, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: id, TenantId: tenant, Pid: pid}).Data(do.AdminDept{Sort: position, UpdatedBy: bizctx.UserID(ctx)}).Update()
			return pgmodel.RequireAffected(result, err, 1, "data.changed")
		})
	})
}
