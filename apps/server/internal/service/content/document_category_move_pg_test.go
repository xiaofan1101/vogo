package content

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 编辑文档分类改上级时，沿新上级往上逐级检查：不能把分类挂到自己的下级（多层以下也不行）下面，否则分类树成环，
// 文档目录在门户和后台都展开不完；挂到别的分支下照常保存。
func TestDocumentCategoryCannotMoveUnderItsDescendantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		root, child, grandchild, other := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, row := range []struct{ id, pid int64 }{{root, 0}, {child, root}, {grandchild, child}, {other, 0}} {
			if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{Id: row.id, TenantId: consts.DefaultTenantId, Pid: row.pid, Name: fmt.Sprintf("移动分类%d", row.id),
				Slug: fmt.Sprintf("move-%d", row.id), Type: consts.CmsDocumentType, Status: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
		}
		move := func(id, pid int64) error {
			return New().DocumentCategoryUpdate(ctx, &model.CmsCategoryUpdateInput{Id: id, CmsCategoryCreateInput: model.CmsCategoryCreateInput{Pid: pid, Name: fmt.Sprintf("移动分类%d", id), Slug: fmt.Sprintf("move-%d", id), Status: consts.StatusEnabled}})
		}
		for _, pid := range []int64{child, grandchild} {
			if err := bizfixture.ExpectClientError(move(root, pid), "content.category_move_to_descendant"); err != nil {
				return fmt.Errorf("moving the root under its descendant %d: %w", pid, err)
			}
		}
		if err := move(child, other); err != nil {
			return fmt.Errorf("moving a category under another branch: %w", err)
		}
		parents, err := dao.CmsCategory.Ctx(ctx).TX(tx).Where(do.CmsCategory{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{root, child}).Fields("id,pid").All()
		if err != nil {
			return err
		}
		for _, row := range parents {
			want := map[int64]int64{root: 0, child: other}[row["id"].Int64()]
			if row["pid"].Int64() != want {
				return fmt.Errorf("category %d has parent %d after the moves, want %d", row["id"].Int64(), row["pid"].Int64(), want)
			}
		}
		return nil
	})
}
