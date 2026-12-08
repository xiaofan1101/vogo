package recycle_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	memberservice "vogo/internal/service/member"
	core "vogo/internal/service/system/recycle"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

func TestDeletedMemberGroupCannotMakeRestrictedMenuPublicPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		groupID, menuID := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Data(do.TenantMemberGroup{Id: groupID, TenantId: consts.DefaultTenantId, Name: "权限回归分组", Code: fmt.Sprintf("deleted_group_%d", groupID), Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberMenu{Id: menuID, TenantId: consts.DefaultTenantId, Name: "分组限定菜单", Path: "/fixture", MenuType: "menu", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Data(do.TenantMemberGroupMenu{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, GroupId: groupID, MenuId: menuID}).Insert(); err != nil {
			return err
		}
		if err := memberservice.Member().GroupDelete(ctx, []int64{groupID}); err == nil || !strings.Contains(err.Error(), "菜单") {
			return fmt.Errorf("deleting a group with menu grants must be blocked: %v", err)
		}
		count, err := dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: consts.DefaultTenantId, MenuId: menuID}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("group deletion removed the menu's visibility restriction")
		}
		if err := memberservice.Member().MenuDelete(ctx, []int64{menuID}); err != nil {
			return err
		}
		if err := memberservice.Member().GroupDelete(ctx, []int64{groupID}); err != nil {
			return err
		}
		groupInput := &model.DeletedDataMutationInput{Resource: "member:group", Ids: []int64{groupID}}
		menuInput := &model.DeletedDataMutationInput{Resource: "member:menu", Ids: []int64{menuID}}
		if err := core.DeletedData().Purge(ctx, groupInput); err == nil {
			return errors.New("purge erased the deleted menu's pending visibility restriction")
		}
		if err := core.DeletedData().Restore(ctx, menuInput); err == nil {
			return errors.New("restored a restricted menu without its group")
		}
		if err := core.DeletedData().Restore(ctx, groupInput); err != nil {
			return err
		}
		if err := core.DeletedData().Restore(ctx, menuInput); err != nil {
			return err
		}
		count, err = dao.TenantMemberGroupMenu.Ctx(ctx).TX(tx).Where(do.TenantMemberGroupMenu{TenantId: consts.DefaultTenantId, MenuId: menuID, GroupId: groupID}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("menu recovery lost its group visibility restriction")
		}
		return nil
	})
}

// insertDeletedMember 直接写入一个已删除的会员（删除人为空，表示本人注销），带一个在用的登录手机号。
func insertDeletedMember(ctx context.Context, tx gdb.TX, anonymized bool) (int64, error) {
	id := snowflake.GenID()
	if _, err := tx.ExecContext(ctx, `INSERT INTO tenant_member(id, tenant_id, user_id, username, status, local_login_enabled, deleted_at, anonymized_at)
		VALUES($1, $2, $3, $4, 1, false, now(), CASE WHEN $5 THEN now() END)`, id, consts.DefaultTenantId, fmt.Sprintf("r%09d", id%1_000_000_000), fmt.Sprintf("recycle_member_%d", id), anonymized); err != nil {
		return 0, err
	}
	phoneID := snowflake.GenID()
	_, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Data(do.TenantMemberPhoneIdentity{Id: phoneID, TenantId: consts.DefaultTenantId, MemberId: id, PhoneCipher: "",
		PhoneHash: fmt.Sprintf("recycle-phone-%d", phoneID), HashKeyVersion: "test", PhoneMasked: "+86***0000", Status: "active", VerifiedAt: gtime.Now()}).Insert()
	return id, err
}

// 回收站里的会员：保留期内恢复后照常使用（登录方式还在）；已清除个人数据的不能恢复；会员永远不能彻底删除。
func TestDeletedMemberRecycleRestorePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		cleared, err := insertDeletedMember(ctx, tx, true)
		if err != nil {
			return err
		}
		if err := core.DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "member:tenant-member", Ids: []int64{cleared}}); err == nil || !strings.Contains(err.Error(), "不能恢复") {
			return fmt.Errorf("a member whose personal data was cleared must not be restored, got %v", err)
		}
		kept, err := insertDeletedMember(ctx, tx, false)
		if err != nil {
			return err
		}
		if err := core.DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: "member:tenant-member", Ids: []int64{kept}}); err == nil {
			return errors.New("members must never be purged: their user_id is kept for good")
		}
		if err := core.DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: "member:tenant-member", Ids: []int64{kept}}); err != nil {
			return fmt.Errorf("a member within the retention must be restorable: %w", err)
		}
		if live, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: kept}).Count(); err != nil || live != 1 {
			return fmt.Errorf("the restored member must be live, got %d (%v)", live, err)
		}
		if active, err := dao.TenantMemberPhoneIdentity.Ctx(ctx).TX(tx).Where(do.TenantMemberPhoneIdentity{TenantId: consts.DefaultTenantId, MemberId: kept, Status: "active"}).Count(); err != nil || active != 1 {
			return fmt.Errorf("the restored member must keep its sign-in phone, got %d (%v)", active, err)
		}
		return nil
	})
}
