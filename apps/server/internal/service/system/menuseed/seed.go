package menuseed

import (
	"strings"

	"vogo/internal/service/system/platformmenu"
	recyclecatalog "vogo/internal/service/system/recycle/catalog"
)

type TenantMenuSeedRow struct {
	Id         int64  `json:"id"`
	Pid        int64  `json:"pid"`
	Level      int    `json:"level"`
	TreePath   string `json:"tree_path"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Path       string `json:"path"`
	Component  string `json:"component"`
	Icon       string `json:"icon"`
	Type       int    `json:"type"`
	AuthCode   string `json:"auth_code"`
	Redirect   string `json:"redirect"`
	HideInMenu bool   `json:"hide_in_menu"`
	AffixTab   bool   `json:"affix_tab"`
	KeepAlive  bool   `json:"keep_alive"`
	Link       string `json:"link"`
	IframeSrc  string `json:"iframe_src"`
	Status     int    `json:"status"`
	Sort       int    `json:"sort"`
	Remark     string `json:"remark"`
}

func BuildTenantSeedMenuAllowSet(rows []TenantMenuSeedRow, packageMenuIds []int64) map[int64]bool {
	allowed := make(map[int64]bool)
	rowById := make(map[int64]TenantMenuSeedRow, len(rows))
	nodes := make([]platformmenu.Node, 0, len(rows))
	for _, row := range rows {
		rowById[row.Id] = row
		nodes = append(nodes, platformmenu.Node{Id: row.Id, Pid: row.Pid, AuthCode: row.AuthCode, Path: row.Path})
	}
	// 平台专属的菜单及其整棵子树不下发给租户：套餐里即使留有这样的 ID（保存后菜单被改了路由或权限码），也在这里过滤掉。
	protected := platformmenu.ProtectedSet(nodes)
	// 租户基础菜单（「我的套餐」「数据导出」）不由套餐勾选决定，所有租户都下发（连同上级目录），保证续费和数据导出入口始终存在。
	baseline := platformmenu.TenantBaselineSet(nodes)
	grantIds := append([]int64{}, packageMenuIds...)
	for _, row := range rows {
		if baseline[row.Id] {
			grantIds = append(grantIds, row.Id)
		}
	}

	for _, menuId := range grantIds {
		if protected[menuId] {
			continue
		}
		for menuId != 0 {
			if allowed[menuId] {
				break
			}
			row, ok := rowById[menuId]
			if !ok {
				break
			}
			allowed[menuId] = true
			menuId = row.Pid
		}
	}
	// The feature is available only for business resources already included in
	// the package. Availability does not grant it to the tenant administrator.
	for _, row := range rows {
		if protected[row.Id] || !recyclecatalog.IsDeletedDataPermission(row.AuthCode) {
			continue
		}
		resource, _, _ := strings.Cut(row.AuthCode, ":deleted:")
		for _, ordinary := range rows {
			if ordinary.AuthCode == recyclecatalog.DeletedDataSeedCode(resource) && allowed[ordinary.Id] {
				allowed[row.Id] = true
				break
			}
		}
	}
	return allowed
}

func TenantMenuBusinessKey(row TenantMenuSeedRow) string {
	// Notification consolidation moves routes without changing the business page.
	// Stable names also distinguish a page from its same-code permission button.
	switch row.Name {
	case "NoticeManagement", "SmsTemplate", "SmsVariable", "SmsLog", "NotificationCenter", "NotificationTemplateCenter", "NotificationDeliveryCenter", "NotificationInbox", "NotificationChannels", "NotificationDeliveries", "NotificationTemplates":
		return "name:" + row.Name
	}
	if row.AuthCode != "" {
		return "auth:" + row.AuthCode
	}
	if row.Path != "" {
		return "path:" + row.Path
	}
	return "name:" + row.Name
}
