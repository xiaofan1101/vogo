package release

import (
	releasev1 "vogo/api/admin/configcenter/release/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func toReleaseItems(data []model.ConfigCenterReleaseItem) []releasev1.Item {
	items := make([]releasev1.Item, 0, len(data))
	for _, item := range data {
		items = append(items, releasev1.Item{
			Id: item.Id, NamespaceId: item.NamespaceId, AppId: item.AppId, AppName: item.AppName,
			Environment: item.Environment, Cluster: item.Cluster, Namespace: item.Namespace,
			ReleaseKey: item.ReleaseKey, Version: item.Version, Title: item.Title, Comment: item.Comment,
			ReleaseType: item.ReleaseType, Status: item.Status, RequestedBy: item.RequestedBy,
			RequestedName: item.RequestedName, ReviewedBy: item.ReviewedBy, ReviewedName: item.ReviewedName,
			ReviewComment: item.ReviewComment, GrayRule: releasev1.GrayRule{IPs: item.GrayRule.IPs, Labels: item.GrayRule.Labels},
			RequestedAt: viewtime.Format(item.RequestedAt), ReviewedAt: viewtime.Format(item.ReviewedAt), PublishedAt: viewtime.Format(item.PublishedAt),
		})
	}
	return items
}
