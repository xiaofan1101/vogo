package menu

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestMenuRejectsDuplicateRouteNameAndButtonCodePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := snowflake.GenID()
		name := fmt.Sprintf("UniqueMenu%d", suffix)
		code := fmt.Sprintf("test:unique:%d", suffix)
		page := &model.MenuCreateInput{Name: name, Title: "页面", Path: fmt.Sprintf("/unique-%d", suffix), Component: "/test/index", Type: menuTypeMenu, AuthCode: code, Status: 1}
		if err := New().Create(ctx, page); err != nil {
			return err
		}
		// 页面与它的按钮可以共用同一个权限标识。
		if err := New().Create(ctx, &model.MenuCreateInput{Name: name + "Btn", Title: "按钮", Type: systemaccess.MenuTypeButton, AuthCode: code, Status: 1}); err != nil {
			return err
		}
		button, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: bizctx.TenantID(ctx), Name: name + "Btn"}).One()
		if err != nil {
			return err
		}
		// 保存自身时不能把自己算成重复。
		if err := New().Update(ctx, &model.MenuUpdateInput{Id: button["id"].Int64(), MenuCreateInput: model.MenuCreateInput{Name: name + "Btn", Title: "按钮改名", Type: systemaccess.MenuTypeButton, AuthCode: code, Status: 1}}); err != nil {
			return err
		}

		err = New().Create(ctx, &model.MenuCreateInput{Name: name, Title: "重复页面", Path: "/other", Type: menuTypeMenu, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "路由名称已存在") {
			t.Fatalf("duplicate route name must be rejected, got %v", err)
		}
		err = New().Create(ctx, &model.MenuCreateInput{Name: name + "Btn2", Title: "按钮二", Type: systemaccess.MenuTypeButton, AuthCode: code, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "权限标识已存在") {
			t.Fatalf("duplicate button permission code must be rejected, got %v", err)
		}
		return nil
	})
}

func TestMenuIdentityIsUniqueInTheDatabasePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		suffix := snowflake.GenID()
		insert := func(name, code string) error {
			_, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: snowflake.GenID(), TenantId: bizctx.TenantID(ctx), Name: name, Title: "按钮", Type: systemaccess.MenuTypeButton, AuthCode: code, Status: 1}).Insert()
			return err
		}
		code := fmt.Sprintf("test:db-unique:%d", suffix)
		if err := insert(fmt.Sprintf("DbUnique%d", suffix), code); err != nil {
			return err
		}
		for _, duplicate := range [][2]string{
			{fmt.Sprintf("DbUnique%d", suffix), fmt.Sprintf("test:db-unique-other:%d", suffix)},
			{fmt.Sprintf("DbUniqueOther%d", suffix), code},
		} {
			// 用保存点隔离预期的唯一冲突，避免整个测试事务失效。
			err := tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error { return insert(duplicate[0], duplicate[1]) })
			if err == nil {
				t.Fatalf("the database must reject duplicate menu identity %v even when writers skip the service check", duplicate)
			}
		}
		return nil
	})
}
