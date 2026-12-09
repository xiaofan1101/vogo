package access

import (
	"context"
	"fmt"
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
