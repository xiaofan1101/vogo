package configcenter

import (
	configcenterapi "vogo/api/admin/configcenter"
	"vogo/internal/model"
)

func ToNamespaceLinkItems(data []model.ConfigCenterNamespaceLinkItem) []configcenterapi.NamespaceLinkItem {
	items := make([]configcenterapi.NamespaceLinkItem, 0, len(data))
	for _, item := range data {
		items = append(items, configcenterapi.NamespaceLinkItem{
			Id: item.Id, TargetClusterId: item.TargetClusterId, SourceNamespaceId: item.SourceNamespaceId,
			NamespaceName: item.NamespaceName, SourceAppId: item.SourceAppId, SourceAppName: item.SourceAppName,
			SourceNamespaceName: item.SourceNamespaceName, Status: item.Status,
		})
	}
	return items
}
