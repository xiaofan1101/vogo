package inbox

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/i18n"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// IsTextKey 判断编码是否为系统站内信（后台站内信、会员消息）的标题或正文：登记在 inbox.json，或在各模块自己的翻译表里
// 以 inbox_ 开头命名（如 flow.inbox_todo_title）。收件箱按译文搜索时只在这些编码里找。
func IsTextKey(key string) bool {
	return strings.HasPrefix(key, "inbox.") || strings.Contains(key, ".inbox_")
}

// TextKeys 返回全部系统站内信编码。
func TextKeys() []string {
	return i18n.Keys(IsTextKey)
}

// SystemText 是系统站内信的标题和正文：存翻译编码和两段共用的参数，读出时按查看人的语言渲染。编码要满足 IsTextKey。
type SystemText struct {
	TitleKey   string
	ContentKey string
	Params     i18n.Params
}

// RecordSystemTx 在调用方的租户事务里给一个用户写一条系统站内信。category 是 system 或 task，
// sourceKey 是事件幂等标识：同一租户同一来源只写一次。调用方负责确认接收用户存在且启用。
func RecordSystemTx(ctx context.Context, tx gdb.TX, tenant, category, sourceKey string, userID int64, text SystemText) error {
	_, err := RecordSystemOnceTx(ctx, tx, tenant, category, sourceKey, userID, text)
	return err
}

// RecordSystemOnceTx 与 RecordSystemTx 相同，另外返回这次是否新写入：同一 sourceKey 已经写过时返回 false。
func RecordSystemOnceTx(ctx context.Context, tx gdb.TX, tenant, category, sourceKey string, userID int64, text SystemText) (bool, error) {
	if err := text.validate(); err != nil {
		return false, err
	}
	id := snowflake.GenID()
	result, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: id, TenantId: tenant, SourceKind: category, SourceKey: sourceKey, Title: text.TitleKey, Content: text.ContentKey, TextParams: text.StoredParams(), Type: 1, Status: 1, TargetType: "users", TargetIds: gjson.New([]int64{userID}), PublishedAt: gtime.Now()}).InsertIgnore()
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
	if _, err = dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(do.AdminNoticeRecipient{Id: snowflake.GenID(), TenantId: tenant, NoticeId: id, UserId: userID, IsRead: false}).Insert(); err != nil {
		return false, err
	}
	return true, nil
}

// StoredParams 返回写进 text_params 列的参数。
func (t SystemText) StoredParams() *gjson.Json {
	return gjson.New(i18n.EncodeParams(t.Params))
}

// IsSystemSource 判断通知来源是否为系统站内信（标题和正文存编码）；公告是用户填写的内容。
func IsSystemSource(sourceKind string) bool {
	return sourceKind == "system" || sourceKind == "task"
}

func (t SystemText) validate() error {
	for _, key := range []string{t.TitleKey, t.ContentKey} {
		if !IsTextKey(key) || !i18n.Has(key) {
			return gerror.Newf("系统站内信编码 %q 没有登记，或没有按 inbox.json、<领域>.inbox_* 命名", key)
		}
	}
	return nil
}
