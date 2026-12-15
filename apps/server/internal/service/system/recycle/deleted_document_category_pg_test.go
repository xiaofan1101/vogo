package recycle

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	contentservice "vogo/internal/service/content"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 文档分类在回收站里时上级被停用：恢复后它的有效状态按上级现在的状态算成停用（门户不公开），上级重新启用后它跟着公开。
func TestDeletedDocumentCategoryRestoreFollowsItsParentStatusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child := snowflake.GenID(), snowflake.GenID()
		for _, row := range []struct{ id, pid int64 }{{parent, 0}, {child, parent}} {
			if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{Id: row.id, TenantId: consts.DefaultTenantId, Pid: row.pid,
				Name: fmt.Sprintf("恢复分类%d", row.id), Slug: fmt.Sprintf("restore-category-%d", row.id), Type: consts.CmsDocumentType,
				Status: consts.StatusEnabled, PathStatus: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
		}
		pathStatus := func() (int, error) {
			value, err := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("path_status").
				Where(do.CmsCategory{Id: child, TenantId: consts.DefaultTenantId}).Value()
			return value.Int(), err
		}
		if err := contentservice.Cms().DocumentCategoryDelete(ctx, []int64{child}); err != nil {
			return err
		}
		if err := contentservice.Cms().DocumentCategoryStatus(ctx, []int64{parent}, consts.StatusDisabled); err != nil {
			return err
		}
		if err := DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "cms:doc-category", Ids: []int64{child}}); err != nil {
			return err
		}
		if got, err := pathStatus(); err != nil || got != consts.StatusDisabled {
			return fmt.Errorf("restored category under a disabled parent has pathStatus status %d (err %v), want disabled", got, err)
		}
		if err := contentservice.Cms().DocumentCategoryStatus(ctx, []int64{parent}, consts.StatusEnabled); err != nil {
			return err
		}
		if got, err := pathStatus(); err != nil || got != consts.StatusEnabled {
			return fmt.Errorf("restored category after enabling its parent has pathStatus status %d (err %v), want enabled", got, err)
		}
		return nil
	})
}
