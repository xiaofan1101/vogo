package menu

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// errorKey 取出按编码创建的报错的编码，其他报错返回空串。
func errorKey(err error) string {
	message, ok := inputerror.Message(err)
	if !ok {
		return ""
	}
	return message.Key
}

// menuChain 是一条用 Edit 建出来的菜单链：顶级目录 → 目录 → 页面 → 按钮，另有一个不相干的顶级目录 other。
// inputs 记着每个菜单保存时的完整参数，移动时只改 Pid 原样提交。
type menuChain struct {
	root, dir, page, button, other int64
	inputs                         map[int64]model.MenuUpdateInput
}

func createChainMenu(ctx context.Context, tx gdb.TX, chain *menuChain, input model.MenuCreateInput) (int64, error) {
	if err := New().Create(ctx, &input); err != nil {
		return 0, err
	}
	value, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Name: input.Name}).Fields("id").Value()
	if err != nil {
		return 0, err
	}
	chain.inputs[value.Int64()] = model.MenuUpdateInput{Id: value.Int64(), MenuCreateInput: input}
	return value.Int64(), nil
}

func createMenuChain(ctx context.Context, tx gdb.TX) (*menuChain, error) {
	suffix := snowflake.GenID()
	chain := &menuChain{inputs: map[int64]model.MenuUpdateInput{}}
	var err error
	if chain.root, err = createChainMenu(ctx, tx, chain, model.MenuCreateInput{Name: fmt.Sprintf("ChainRoot%d", suffix), Title: "顶级目录", Path: fmt.Sprintf("/chain-%d", suffix), Type: MenuTypeDirectory, Status: 1}); err != nil {
		return nil, err
	}
	if chain.dir, err = createChainMenu(ctx, tx, chain, model.MenuCreateInput{Pid: chain.root, Name: fmt.Sprintf("ChainDir%d", suffix), Title: "下级目录", Path: fmt.Sprintf("/chain-%d/dir", suffix), Type: MenuTypeDirectory, Status: 1}); err != nil {
		return nil, err
	}
	if chain.page, err = createChainMenu(ctx, tx, chain, model.MenuCreateInput{Pid: chain.dir, Name: fmt.Sprintf("ChainPage%d", suffix), Title: "页面", Path: fmt.Sprintf("/chain-%d/dir/page", suffix), Component: "/test/index", Type: menuTypeMenu, Status: 1}); err != nil {
		return nil, err
	}
	if chain.button, err = createChainMenu(ctx, tx, chain, model.MenuCreateInput{Pid: chain.page, Name: fmt.Sprintf("ChainButton%d", suffix), Title: "按钮", Type: systemaccess.MenuTypeButton, AuthCode: fmt.Sprintf("chain:test:%d", suffix), Status: 1}); err != nil {
		return nil, err
	}
	if chain.other, err = createChainMenu(ctx, tx, chain, model.MenuCreateInput{Name: fmt.Sprintf("ChainOther%d", suffix), Title: "另一个目录", Path: fmt.Sprintf("/chain-other-%d", suffix), Type: MenuTypeDirectory, Status: 1}); err != nil {
		return nil, err
	}
	return chain, nil
}

// moveMenu 把菜单原样保存到新的上级下。
func (chain *menuChain) moveMenu(ctx context.Context, id, pid int64) error {
	input := chain.inputs[id]
	input.Pid = pid
	return New().Update(ctx, &input)
}

// menuPosition 读出菜单的上级、层级和 tree_path。
func menuPosition(ctx context.Context, tx gdb.TX, id int64) (pid int64, level int, treePath string, err error) {
	row, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId}).Fields("pid,level,tree_path").One()
	if err != nil {
		return 0, 0, "", err
	}
	return row["pid"].Int64(), row["level"].Int(), row["tree_path"].String(), nil
}

// 菜单的上级不能是它自己，也不能是它的任何下级（直接下级或更深的子孙），否则菜单树出现环；被拒绝的移动不改动菜单位置。
func TestMenuParentCannotBeItselfOrItsDescendantPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		chain, err := createMenuChain(ctx, tx)
		if err != nil {
			return err
		}
		for _, move := range []struct {
			name   string
			parent int64
			want   string
		}{
			{"itself", chain.root, "menu.parent_self"},
			{"its child", chain.dir, "menu.move_into_child"},
			{"its grandchild", chain.page, "menu.move_into_child"},
		} {
			if err := chain.moveMenu(ctx, chain.root, move.parent); errorKey(err) != move.want {
				return fmt.Errorf("moving a menu under %s must fail with %s, got %v", move.name, move.want, err)
			}
		}
		pid, level, treePath, err := menuPosition(ctx, tx, chain.root)
		if err != nil {
			return err
		}
		if pid != 0 || level != 1 || treePath != "0/" {
			return fmt.Errorf("a rejected move must leave the menu in place, got pid=%d level=%d tree_path=%s", pid, level, treePath)
		}
		return nil
	})
}

// 移动菜单后，它所有子孙（直接下级到最深的按钮）的 tree_path 和层级跟着更新，与新位置一致。
func TestMovingMenuRewritesItsDescendantsTreePathsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		chain, err := createMenuChain(ctx, tx)
		if err != nil {
			return err
		}
		if err := chain.moveMenu(ctx, chain.root, chain.other); err != nil {
			return fmt.Errorf("move the menu under another directory: %w", err)
		}
		for _, want := range []struct {
			id       int64
			pid      int64
			level    int
			treePath string
		}{
			{chain.root, chain.other, 2, fmt.Sprintf("0/%d/", chain.other)},
			{chain.dir, chain.root, 3, fmt.Sprintf("0/%d/%d/", chain.other, chain.root)},
			{chain.page, chain.dir, 4, fmt.Sprintf("0/%d/%d/%d/", chain.other, chain.root, chain.dir)},
			{chain.button, chain.page, 5, fmt.Sprintf("0/%d/%d/%d/%d/", chain.other, chain.root, chain.dir, chain.page)},
		} {
			pid, level, treePath, err := menuPosition(ctx, tx, want.id)
			if err != nil {
				return err
			}
			if pid != want.pid || level != want.level || treePath != want.treePath {
				return fmt.Errorf("menu %d after the move: got pid=%d level=%d tree_path=%s, want pid=%d level=%d tree_path=%s",
					want.id, pid, level, treePath, want.pid, want.level, want.treePath)
			}
		}
		return nil
	})
}

// insertRole 提交一个普通角色。
func insertRole(t *testing.T, ct bizfixture.CommittedTenant) int64 {
	t.Helper()
	id := snowflake.GenID()
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: id, TenantId: ct.ID, Name: "菜单持有角色", Code: fmt.Sprintf("menu_holder_%d", id),
			DataScope: systemaccess.DataScopeSelf, Status: consts.StatusEnabled}).Insert()
		return err
	})
	return id
}

// createMenu 以操作人身份经 Edit 新建菜单（已提交）并授给 holders 里的角色，返回带编号的完整保存参数。
func createMenu(t *testing.T, ct bizfixture.CommittedTenant, input model.MenuCreateInput, holders ...int64) model.MenuUpdateInput {
	t.Helper()
	if err := New().Create(ct.ActorContext(), &input); err != nil {
		t.Fatalf("create menu %s: %v", input.Name, err)
	}
	id, err := g.DB().GetValue(context.Background(), "SELECT id FROM shared.admin_menu WHERE tenant_id = $1 AND name = $2", ct.ID, input.Name)
	if err != nil {
		t.Fatal(err)
	}

	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		for _, role := range holders {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: ct.ID, RoleId: role, MenuId: id.Int64()}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
	return model.MenuUpdateInput{Id: id.Int64(), MenuCreateInput: input}
}

// committedMenuPosition 读出已提交菜单的上级、层级和 tree_path。
func committedMenuPosition(t *testing.T, ct bizfixture.CommittedTenant, id int64) (pid int64, level int, treePath string) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), "SELECT pid, level, tree_path FROM shared.admin_menu WHERE tenant_id = $1 AND id = $2", ct.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	return row["pid"].Int64(), row["level"].Int(), row["tree_path"].String()
}

// 移动菜单在一个事务里改写子孙的 tree_path、改菜单本身，再给持有它的角色补上新上级；最后一步被拒绝时前面的改写一起回滚，
// 菜单和子孙都留在原位。
func TestRejectedMenuMoveLeavesTheSubtreeInPlacePostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	suffix := snowflake.GenID()
	holder := insertRole(t, ct)
	page := createMenu(t, ct, model.MenuCreateInput{Name: fmt.Sprintf("RollbackPage%d", suffix), Title: "被移动页面", Path: fmt.Sprintf("/rollback-%d", suffix),
		Component: "/test/index", Type: menuTypeMenu, Status: 1}, ct.AdminRole, holder)
	button := createMenu(t, ct, model.MenuCreateInput{Pid: page.Id, Name: fmt.Sprintf("RollbackButton%d", suffix), Title: "按钮",
		Type: systemaccess.MenuTypeButton, AuthCode: fmt.Sprintf("rollback:test:%d", suffix), Status: 1}, ct.AdminRole, holder)
	// holder 没有这个页面，移动时不能借移动把页面授给它。
	host := createMenu(t, ct, model.MenuCreateInput{Name: fmt.Sprintf("RollbackHost%d", suffix), Title: "新上级页面", Path: fmt.Sprintf("/rollback-host-%d", suffix),
		Component: "/test/index", Type: menuTypeMenu, Status: 1}, ct.AdminRole)

	move := page
	move.Pid = host.Id
	if err := New().Update(ct.ActorContext(), &move); errorKey(err) != "menu.move_parent_not_held" {
		t.Errorf("moving under a page the holder lacks must fail with menu.move_parent_not_held, got %v", err)
	}
	for _, want := range []struct {
		id       int64
		pid      int64
		level    int
		treePath string
	}{
		{page.Id, 0, 1, "0/"},
		{button.Id, page.Id, 2, fmt.Sprintf("0/%d/", page.Id)},
	} {
		if pid, level, treePath := committedMenuPosition(t, ct, want.id); pid != want.pid || level != want.level || treePath != want.treePath {
			t.Errorf("menu %d after the rejected move: got pid=%d level=%d tree_path=%s, want pid=%d level=%d tree_path=%s",
				want.id, pid, level, treePath, want.pid, want.level, want.treePath)
		}
	}
}

// 移动菜单在同一个事务里锁住新上级：同时删除这个上级时，移动等删除提交后读到上级已删除，拒绝移动。
// 不锁的话移动读到删除前的上级，菜单挂到已删除的上级下，从菜单树里消失。
func TestMovingUnderAParentDeletedMeanwhileIsRejectedPostgres(t *testing.T) {
	ct := bizfixture.NewCommittedTenant(t)
	suffix := snowflake.GenID()
	parent := createMenu(t, ct, model.MenuCreateInput{Name: fmt.Sprintf("RaceParent%d", suffix), Title: "被删除的上级", Path: fmt.Sprintf("/race-parent-%d", suffix),
		Type: MenuTypeDirectory, Status: 1})
	moved := createMenu(t, ct, model.MenuCreateInput{Name: fmt.Sprintf("RaceMoved%d", suffix), Title: "被移动目录", Path: fmt.Sprintf("/race-moved-%d", suffix),
		Type: MenuTypeDirectory, Status: 1})
	ctx := ct.ActorContext()
	move := moved
	move.Pid = parent.Id

	moveErr, err := pgtest.ContendWithHeldLocks(ctx, func(txCtx context.Context, _ gdb.TX) error {
		return New().Delete(txCtx, []int64{parent.Id})
	}, func() error {
		return New().Update(ctx, &move)
	})
	if err != nil {
		t.Fatalf("delete the parent: %v", err)
	}
	if pid, level, treePath := committedMenuPosition(t, ct, moved.Id); pid != 0 || level != 1 || treePath != "0/" {
		t.Fatalf("a menu must not end up under a deleted parent: got pid=%d level=%d tree_path=%s", pid, level, treePath)
	}
	if errorKey(moveErr) != "menu.not_found" {
		t.Fatalf("moving under a parent deleted meanwhile must fail with menu.not_found, got %v", moveErr)
	}
}
