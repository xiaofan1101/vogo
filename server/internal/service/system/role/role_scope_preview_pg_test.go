package role

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 预览只用于展示：数据范围较窄的管理员查看更宽范围的角色时能看到预览，但只看到自己范围内的部门。
func TestScopePreviewWorksForRolesBroaderThanTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, []string{"system:role:edit"}); err != nil {
			return err
		}
		preview, err := New().ScopePreview(ctx, model.RoleScopePreviewInput{DataScope: systemaccess.DataScopeAll})
		if err != nil {
			return fmt.Errorf("previewing a role broader than the operator must work: %w", err)
		}
		if preview.ProposedScope != systemaccess.DataScopeAll {
			return fmt.Errorf("preview scope = %d", preview.ProposedScope)
		}
		outside := snowflake.GenID()
		preview, err = New().ScopePreview(ctx, model.RoleScopePreviewInput{DataScope: systemaccess.DataScopeDept, DeptIds: []int64{outside}})
		if err != nil {
			return err
		}
		if previewReason(preview, outside) != "" || preview.ProposedDeptTotal != 0 {
			return fmt.Errorf("the preview must not reveal departments outside the operator's scope, got %+v", preview)
		}
		return nil
	})
}

// 预览里目标账号的部门与用户列表一样受操作人对所属部门字段的权限控制：隐藏时不返回账号部门、账号当前的部门范围，
// 也不按账号部门展开「本部门」，只保留操作人自己提交的自定义部门。
func TestScopePreviewHidesTheAccountDepartmentWhenTheFieldIsHiddenPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		dept, extra := snowflake.GenID(), snowflake.GenID()
		for _, id := range []int64{dept, extra} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("预览部门%d", id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		target, err := bizfixture.InsertScopedRole(ctx, tx, systemaccess.DataScopeDept)
		if err != nil {
			return err
		}
		user, err := bizfixture.InsertGrantEffectUser(ctx, tx, dept, target)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:role:edit"}); err != nil {
			return err
		}
		actorRole, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		input := model.RoleScopePreviewInput{UserId: user, DataScope: systemaccess.DataScopeDept, DeptIds: []int64{extra}}
		preview, err := New().ScopePreview(ctx, input)
		if err != nil {
			return err
		}
		if preview.DeptId != fmt.Sprint(dept) || preview.DeptName == "" || previewReason(preview, dept) != "base" || previewReason(preview, extra) != "extra" {
			return fmt.Errorf("a visible department must stay in the preview, got %+v", preview)
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, actorRole, "system:user.deptId:hidden"); err != nil {
			return err
		}
		if preview, err = New().ScopePreview(ctx, input); err != nil {
			return err
		}
		if preview.DeptId != "" || preview.DeptName != "" || previewReason(preview, dept) != "" {
			return fmt.Errorf("a hidden department must not appear in the preview, got %+v", preview)
		}
		if previewReason(preview, extra) != "extra" {
			return fmt.Errorf("the operator's own custom departments must stay in the preview, got %+v", preview)
		}
		return nil
	})
}

// previewReason 返回部门在预览清单里的标记，不在清单里返回空串。
func previewReason(preview *model.RoleScopePreview, id int64) string {
	for _, dept := range preview.Departments {
		if dept.Id == fmt.Sprint(id) {
			return dept.Reason
		}
	}
	return ""
}
