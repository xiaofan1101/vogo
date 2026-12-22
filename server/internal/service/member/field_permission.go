package member

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
)

// 字段守卫比对会员字段前，先做与会员写入时相同的创建人数据范围检查：范围外的会员按服务层的“无数据权限”返回，
// 不会因提交的字段值猜对猜错而得到不同结果。
func init() {
	fieldpolicy.RegisterRecordAccess("member:tenant-member", fieldpolicy.Int64RecordAccess(checkMemberDataScopeTx))
}

// checkMemberDataScopeTx 判断操作人能否操作会员 id（按创建人数据范围）。
func checkMemberDataScopeTx(ctx context.Context, tx gdb.TX, id int64) error {
	return systemaccess.CheckCreatorDataScopeAccessTx(ctx, tx, "tenant_member", "m", id)
}
