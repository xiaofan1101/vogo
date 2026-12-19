package menu

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 拖拽排序一次提交同一父级下全部子菜单的新顺序。
func TestMenuSortReordersSiblingsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		suffix := snowflake.GenID()
		if err := Menu().Edit(ctx, &model.MenuEditInput{Name: fmt.Sprintf("SortDir%d", suffix), Title: "目录", Path: fmt.Sprintf("/sort-%d", suffix), Type: MenuTypeDirectory, Status: 1}); err != nil {
			return err
		}
		parent, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Name: fmt.Sprintf("SortDir%d", suffix)}).Fields("id").Value()
		if err != nil {
			return err
		}
		for index := range 3 {
			name := fmt.Sprintf("SortPage%d_%d", suffix, index)
			if err := Menu().Edit(ctx, &model.MenuEditInput{Pid: parent.Int64(), Name: name, Title: name, Path: fmt.Sprintf("/sort-%d/%d", suffix, index), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
				return err
			}
		}
		children, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Pid: parent.Int64()}).OrderAsc("sort").Fields("id").Array()
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(children))
		for _, child := range children {
			ids = append(ids, child.Int64())
		}
		if len(ids) != 3 {
			return fmt.Errorf("expected 3 siblings, got %d", len(ids))
		}
		reversed := slices.Clone(ids)
		slices.Reverse(reversed)
		readonly := fieldpolicy.With(ctx, fieldpolicy.Policy{"system:menu.sort": "readonly"}, "system:menu")
		if err := Menu().Sort(readonly, parent.Int64(), ids, reversed); err == nil {
			return fmt.Errorf("read-only change accepted")
		}
		if err := Menu().Sort(ctx, parent.Int64(), ids[:2], ids[:2]); err == nil {
			return fmt.Errorf("incomplete sibling list accepted")
		}
		if err := Menu().Sort(ctx, parent.Int64(), ids, []int64{ids[0], ids[1], parent.Int64()}); err == nil {
			return fmt.Errorf("cross-group change accepted")
		}
		ctx = fieldpolicy.With(ctx, fieldpolicy.Policy{}, "system:menu")

		if err := Menu().Sort(ctx, parent.Int64(), ids, reversed); err != nil {
			return err
		}
		if err := Menu().Sort(ctx, parent.Int64(), ids, ids); err == nil {
			return fmt.Errorf("stale original order accepted")
		}
		if err := Menu().Sort(ctx, parent.Int64(), reversed, []int64{ids[0], ids[0], ids[1]}); err == nil {
			return fmt.Errorf("duplicate ids accepted")
		}
		ordered, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Pid: parent.Int64()}).OrderAsc("sort").Fields("id").Array()
		if err != nil {
			return err
		}
		for index, value := range ordered {
			if value.Int64() != reversed[index] {
				return fmt.Errorf("menus must follow the dragged order %v, got %v", reversed, ordered)
			}
		}

		if err := Menu().Sort(ctx, parent.Int64(), reversed, reversed[:2]); err == nil {
			return fmt.Errorf("a partial order must be rejected")
		}
		if err := Menu().Sort(ctx, 0, reversed, ids); err == nil {
			return fmt.Errorf("menus of another parent must be rejected")
		}
		return nil
	})
}
