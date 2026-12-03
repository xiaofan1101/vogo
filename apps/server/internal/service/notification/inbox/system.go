package inbox

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

// RecordSystemTx 在调用方的租户事务里给一个用户写一条系统站内信。category 是 system 或 task，
// sourceKey 是事件幂等标识：同一租户同一来源只写一次。调用方负责确认接收用户存在且启用。
func RecordSystemTx(ctx context.Context, tx gdb.TX, tenant, category, sourceKey string, userID int64, title, content string) error {
	_, err := RecordSystemOnceTx(ctx, tx, tenant, category, sourceKey, userID, title, content)
	return err
}

// RecordSystemOnceTx 与 RecordSystemTx 相同，另外返回这次是否新写入：同一 sourceKey 已经写过时返回 false。
func RecordSystemOnceTx(ctx context.Context, tx gdb.TX, tenant, category, sourceKey string, userID int64, title, content string) (bool, error) {
	id := utility.GenID()
	result, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: id, TenantId: tenant, SourceKind: category, SourceKey: sourceKey, Title: title, Content: content, Type: 1, Status: 1, TargetType: "users", TargetIds: gjson.New([]int64{userID}), PublishedAt: gtime.Now()}).InsertIgnore()
	if err != nil {
		return false, err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if added == 0 {
		return false, nil
	}
	if _, err = dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(do.AdminNoticeRecipient{Id: utility.GenID(), TenantId: tenant, NoticeId: id, UserId: userID, IsRead: false}).Insert(); err != nil {
		return false, err
	}
	return true, nil
}
