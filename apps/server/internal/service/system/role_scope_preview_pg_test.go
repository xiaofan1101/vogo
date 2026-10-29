package system

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 预览只用于展示：数据范围较窄的管理员查看更宽范围的角色时能看到预览，但只看到自己范围内的部门。
func TestScopePreviewWorksForRolesBroaderThanTheOperatorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, []string{"system:role:edit"}); err != nil {
			return err
		}
		preview, err := Role().ScopePreview(ctx, model.RoleScopePreviewInput{DataScope: DataScopeAll})
		if err != nil {
			return fmt.Errorf("previewing a role broader than the operator must work: %w", err)
		}
		if preview.ProposedScope != DataScopeAll {
			return fmt.Errorf("preview scope = %d", preview.ProposedScope)
		}
		outside := utility.GenID()
		preview, err = Role().ScopePreview(ctx, model.RoleScopePreviewInput{DataScope: DataScopeDept, DeptIds: []int64{outside}})
		if err != nil {
			return err
		}
		for _, id := range preview.ProposedDeptIds {
			if id == fmt.Sprint(outside) {
				return fmt.Errorf("the preview must not reveal departments outside the operator's scope")
			}
		}
		return nil
	})
}
