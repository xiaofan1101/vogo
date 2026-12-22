package identity

import (
	"context"

	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// identityReasonsKey 是多条说明合在一起时存的编码，参数 reasons 是说明列表，渲染时按语言用分号连接。
const identityReasonsKey = "identity.reasons"

// identityPlanItem 是同步预览里的一项变更。说明是编码加参数，可以有多条（先写的在前）；写进 admin_identity_sync_item 时
// reason 列存编码、text_params 列存参数，读出时按查看人的语言渲染（见 presentIdentitySyncItems）。
type identityPlanItem struct {
	ObjectType string
	ExternalId string
	Name       string
	Action     string
	Reasons    []i18n.Message
}

// identityReasons 创建只有一条说明的列表。
func identityReasons(key string, params ...i18n.Params) []i18n.Message {
	return []i18n.Message{i18n.M(key, params...)}
}

// storedReason 返回写进表的说明：没有说明时编码为空；一条说明原样存；多条说明存成列表。
func (item identityPlanItem) storedReason() i18n.Message {
	switch len(item.Reasons) {
	case 0:
		return i18n.Message{}
	case 1:
		return item.Reasons[0]
	}
	reasons := make(i18n.List, 0, len(item.Reasons))
	for _, reason := range item.Reasons {
		reasons = append(reasons, reason)
	}
	return i18n.M(identityReasonsKey, i18n.Params{"reasons": reasons})
}

// identitySyncItemData 把预览的一项转成写入 admin_identity_sync_item 的数据。
func identitySyncItemData(tenant string, runID int64, item identityPlanItem) do.AdminIdentitySyncItem {
	reason := item.storedReason()
	return do.AdminIdentitySyncItem{Id: snowflake.GenID(), TenantId: tenant, RunId: runID, ObjectType: item.ObjectType, ExternalId: item.ExternalId,
		Name: item.Name, Action: item.Action, Reason: reason.Key, TextParams: i18n.ParamsJSON(reason.Params)}
}

// identitySyncItemRow 是从 admin_identity_sync_item 读出的一行，参数列只在渲染说明时使用，不返回给接口。
type identitySyncItemRow struct {
	Id         int64  `json:"id"`
	ObjectType string `json:"object_type"`
	ExternalId string `json:"external_id"`
	Name       string `json:"name"`
	Action     string `json:"action"`
	Reason     string `json:"reason"`
	TextParams string `json:"text_params"`
}

// presentIdentitySyncItems 把读出的明细转成接口返回的结构，说明按查看人的语言渲染。
func presentIdentitySyncItems(ctx context.Context, rows []identitySyncItemRow) []model.IdentitySyncItem {
	items := make([]model.IdentitySyncItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.IdentitySyncItem{Id: row.Id, ObjectType: row.ObjectType, ExternalId: row.ExternalId, Name: row.Name,
			Action: row.Action, Reason: i18n.Stored(ctx, row.Reason, row.TextParams)})
	}
	return items
}
