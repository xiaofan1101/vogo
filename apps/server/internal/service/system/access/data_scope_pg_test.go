package access

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/test/bizfixture"
)

// 附件等业务在自己的短事务里检查上传人的数据范围，检查必须读调用方传入的事务：事务里刚写入、还没提交的记录和
// 操作人的角色，另开连接读不到，会把本人刚上传的文件判成无权，或者按事务外的旧角色判断数据范围。
func TestCreatorDataScopeCheckReadsTheCallerTransactionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 操作人、角色和两条附件都只写在夹具事务里，没有提交；操作人只有本人范围。
		if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeSelf, nil); err != nil {
			return err
		}
		own, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "own.png", "png")
		if err != nil {
			return err
		}
		others, err := bizfixture.InsertTestAttachment(ctx, tx, f.User, "others.png", "png")
		if err != nil {
			return err
		}
		// 上下文不带事务：检查只能经参数 tx 看到上面的数据。
		plain := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.Actor})
		if err := CheckCreatorDataScopeAccessTx(plain, tx, "sys_attachment", "a", own); err != nil {
			return fmt.Errorf("the actor's own uncommitted attachment must be in scope inside the caller's transaction, got %v", err)
		}
		if err := CheckCreatorDataScopeAccessTx(plain, tx, "sys_attachment", "a", others); gerror.Code(err).Code() != consts.CodeNoPermission {
			return fmt.Errorf("another user's attachment must be outside the actor's self scope, got %v", err)
		}
		return nil
	})
}

// 删除附件前按上传人检查操作人的数据范围（请求事务里调用）：仅本人只能删自己上传的；本部门能删同部门同事的，删不了
// 下级部门的；本部门及以下连下级部门的也能删；部门外的人上传的一律不能删。角色都已失效时按仅本人处理。
// 防的是数据范围受限的管理员删掉范围外的人上传的文件。
func TestCreatorDataScopeCheckFollowsTheActorDeptPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, parent); err != nil {
			return err
		}
		colleague, err := bizfixture.InsertGrantEffectUser(ctx, tx, parent)
		if err != nil {
			return err
		}
		subordinate, err := bizfixture.InsertGrantEffectUser(ctx, tx, child)
		if err != nil {
			return err
		}
		outsider, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0)
		if err != nil {
			return err
		}
		attachments := map[string]int64{}
		for name, creator := range map[string]int64{"own": f.Actor, "colleague": colleague, "subordinate": subordinate, "outsider": outsider} {
			if attachments[name], err = bizfixture.InsertTestAttachment(ctx, tx, creator, name+".png", "png"); err != nil {
				return err
			}
		}
		check := func(label string, allowed ...string) error {
			for name, id := range attachments {
				err := CheckCreatorDataScopeAccess(ctx, "sys_attachment", "a", id)
				if want := slices.Contains(allowed, name); want && err != nil {
					return fmt.Errorf("%s scope: the %s attachment must be deletable, got %v", label, name, err)
				} else if !want && gerror.Code(err).Code() != consts.CodeNoPermission {
					return fmt.Errorf("%s scope: the %s attachment must be denied, got %v", label, name, err)
				}
			}
			return nil
		}
		for _, tc := range []struct {
			label   string
			scope   int
			allowed []string
		}{
			{"self", DataScopeSelf, []string{"own"}},
			{"dept", DataScopeDept, []string{"own", "colleague"}},
			{"dept and children", DataScopeDeptAndChildren, []string{"own", "colleague", "subordinate"}},
		} {
			if err := bizfixture.SetActorPermissions(ctx, tx, f, tc.scope, nil); err != nil {
				return err
			}
			if err := check(tc.label, tc.allowed...); err != nil {
				return err
			}
		}
		role, err := bizfixture.ActorRoleID(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleValidity(ctx, tx, role, nil, bizfixture.HoursFromNow(-1)); err != nil {
			return err
		}
		return check("expired role", "own")
	})
}
