package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

func TestMenuRejectsDuplicateRouteNameAndButtonCodePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := utility.GenID()
		name := fmt.Sprintf("UniqueMenu%d", suffix)
		code := fmt.Sprintf("test:unique:%d", suffix)
		page := &model.MenuEditInput{Name: name, Title: "页面", Path: fmt.Sprintf("/unique-%d", suffix), Component: "/test/index", Type: menuTypeMenu, AuthCode: code, Status: 1}
		if err := Menu().Edit(ctx, page); err != nil {
			return err
		}
		// 页面与它的按钮可以共用同一个权限标识。
		if err := Menu().Edit(ctx, &model.MenuEditInput{Name: name + "Btn", Title: "按钮", Type: menuTypeButton, AuthCode: code, Status: 1}); err != nil {
			return err
		}
		button, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Name: name + "Btn"}).One()
		if err != nil {
			return err
		}
		// 保存自身时不能把自己算成重复。
		if err := Menu().Edit(ctx, &model.MenuEditInput{Id: button["id"].Int64(), Name: name + "Btn", Title: "按钮改名", Type: menuTypeButton, AuthCode: code, Status: 1}); err != nil {
			return err
		}

		err = Menu().Edit(ctx, &model.MenuEditInput{Name: name, Title: "重复页面", Path: "/other", Type: menuTypeMenu, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "路由名称已存在") {
			t.Fatalf("duplicate route name must be rejected, got %v", err)
		}
		err = Menu().Edit(ctx, &model.MenuEditInput{Name: name + "Btn2", Title: "按钮二", Type: menuTypeButton, AuthCode: code, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "权限标识已存在") {
			t.Fatalf("duplicate button permission code must be rejected, got %v", err)
		}
		return nil
	})
}
