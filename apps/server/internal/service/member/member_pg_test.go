package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	recycleservice "vogo/internal/service/system/recycle"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertLevelWithMemberTx 在默认租户建一个启用的会员等级，并挂一个启用的会员，返回等级和会员的编号。
func insertLevelWithMemberTx(ctx context.Context, tx gdb.TX, actor int64) (levelID, memberID int64, err error) {
	levelID, memberID = snowflake.GenID(), snowflake.GenID()
	if _, err = dao.TenantMemberLevel.Ctx(ctx).TX(tx).Data(do.TenantMemberLevel{Id: levelID, TenantId: consts.DefaultTenantId,
		Name: "占用测试等级", Code: fmt.Sprintf("in_use_%d", levelID), PointsMin: 0, Discount: 1, Status: consts.StatusEnabled, CreatedBy: actor}).Insert(); err != nil {
		return 0, 0, err
	}
	userID, err := generateMemberUserID()
	if err != nil {
		return 0, 0, err
	}
	if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId, UserId: userID,
		Username: fmt.Sprintf("level_member_%d", memberID), Password: "unused", Status: consts.StatusEnabled, LevelId: levelID, CreatedBy: actor}).Insert(); err != nil {
		return 0, 0, err
	}
	return levelID, memberID, nil
}

func memberLevelExistsTx(ctx context.Context, tx gdb.TX, levelID int64) (bool, error) {
	count, err := dao.TenantMemberLevel.Ctx(ctx).TX(tx).Where(do.TenantMemberLevel{Id: levelID, TenantId: consts.DefaultTenantId}).Count()
	return count > 0, err
}

// 会员等级下还有会员时不能删除：报 member.level_in_use，等级保留。会员被删除（进回收站，只打删除标记）后不再占用等级，
// 等级可以删除。
func TestLevelDeleteRejectsLevelsStillInUsePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		levelID, memberID, err := insertLevelWithMemberTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}

		err = Member().LevelDelete(ctx, []int64{levelID})
		if message, _ := inputerror.Message(err); message.Key != "member.level_in_use" {
			return fmt.Errorf("deleting a level that still has a member got %v, want member.level_in_use", err)
		}
		if exists, err := memberLevelExistsTx(ctx, tx, levelID); err != nil || !exists {
			return fmt.Errorf("a level in use must stay after the rejected delete, exists=%v err=%v", exists, err)
		}

		if err := Member().Delete(ctx, []int64{memberID}); err != nil {
			return fmt.Errorf("delete member: %w", err)
		}
		if err := Member().LevelDelete(ctx, []int64{levelID}); err != nil {
			return fmt.Errorf("a level whose only member is in the recycle bin must be deletable: %w", err)
		}
		if exists, err := memberLevelExistsTx(ctx, tx, levelID); err != nil || exists {
			return fmt.Errorf("the level must be gone after the delete, exists=%v err=%v", exists, err)
		}
		return nil
	})
}

// 删除等级时，回收站里仍指向它的会员改为无等级：会员不会被彻底删除，可能由后台或本人恢复，
// 恢复后不能指向已删除的等级（否则后台不换等级就保存不了）。
func TestLevelDeleteDetachesMembersInTheRecycleBinPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		levelID, memberID, err := insertLevelWithMemberTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		if err := Member().Delete(ctx, []int64{memberID}); err != nil {
			return fmt.Errorf("delete member: %w", err)
		}
		if err := Member().LevelDelete(ctx, []int64{levelID}); err != nil {
			return fmt.Errorf("delete level: %w", err)
		}
		if levelID, err := memberLevelIDTx(ctx, tx, memberID); err != nil || levelID != 0 {
			return fmt.Errorf("a member in the recycle bin must lose the deleted level, level_id=%d err=%v", levelID, err)
		}
		restore := &model.DeletedDataMutationInput{Resource: "member:tenant-member", Ids: []int64{memberID}}
		if err := recycleservice.DeletedData().Restore(ctx, restore); err != nil {
			return fmt.Errorf("restore member: %w", err)
		}
		if levelID, err := memberLevelIDTx(ctx, tx, memberID); err != nil || levelID != 0 {
			return fmt.Errorf("the restored member must have no level, level_id=%d err=%v", levelID, err)
		}
		return nil
	})
}

// memberLevelIDTx 读出会员（含回收站里的）当前的等级，无等级时为 0。
func memberLevelIDTx(ctx context.Context, tx gdb.TX, memberID int64) (int64, error) {
	value, err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().Where(do.TenantMember{Id: memberID, TenantId: consts.DefaultTenantId}).
		Fields("COALESCE(level_id, 0)").Value()
	return value.Int64(), err
}
