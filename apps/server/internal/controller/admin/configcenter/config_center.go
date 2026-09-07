package configcenter

import (
	"context"

	v1 "vogo/api/admin/configcenter"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
	configService "vogo/internal/service/configcenter"
)

var ConfigCenter = cConfigCenter{}

type cConfigCenter struct{}

func (c *cConfigCenter) AppList(ctx context.Context, req *v1.AppListReq) (*v1.AppListRes, error) {
	data, err := configService.ConfigCenter().AppList(ctx, model.ConfigCenterAppListInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		Keyword:               req.Keyword, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.AppItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.AppItem{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, AppId: item.AppId, Name: item.Name, Owner: item.Owner, Description: item.Description, Status: item.Status})
	}
	return &v1.AppListRes{Items: items, Total: data.Total}, nil
}

func (c *cConfigCenter) AppSave(ctx context.Context, req *v1.AppSaveReq) (*v1.AppSaveRes, error) {
	id, err := configService.ConfigCenter().AppSave(ctx, model.ConfigCenterAppSaveInput{
		Id: req.Id, AppId: req.AppId, Name: req.Name, Owner: req.Owner,
		Description: req.Description, Status: req.Status,
	})
	return &v1.AppSaveRes{Id: id}, err
}

func (c *cConfigCenter) AppDelete(ctx context.Context, req *v1.AppDeleteReq) (*v1.AppDeleteRes, error) {
	err := configService.ConfigCenter().AppDelete(ctx, req.Ids)
	return &v1.AppDeleteRes{}, err
}

func (c *cConfigCenter) AppStatus(ctx context.Context, req *v1.AppStatusReq) (*v1.AppStatusRes, error) {
	err := configService.ConfigCenter().AppStatus(ctx, req.Ids, req.Status)
	return &v1.AppStatusRes{}, err
}

func (c *cConfigCenter) EnvironmentList(ctx context.Context, req *v1.EnvironmentListReq) (*v1.EnvironmentListRes, error) {
	data, err := configService.ConfigCenter().EnvironmentList(ctx, req.AppId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.EnvironmentItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.EnvironmentItem{Id: item.Id, AppId: item.AppId, Code: item.Code, Name: item.Name, RequireApproval: item.RequireApproval, Status: item.Status, Sort: item.Sort})
	}
	return &v1.EnvironmentListRes{Items: items}, nil
}

func (c *cConfigCenter) EnvironmentSave(ctx context.Context, req *v1.EnvironmentSaveReq) (*v1.EnvironmentSaveRes, error) {
	id, err := configService.ConfigCenter().EnvironmentSave(ctx, model.ConfigCenterEnvironmentSaveInput{
		Id: req.Id, AppId: req.AppId, Code: req.Code, Name: req.Name,
		RequireApproval: req.RequireApproval, Status: req.Status, Sort: req.Sort,
	})
	return &v1.EnvironmentSaveRes{Id: id}, err
}

func (c *cConfigCenter) EnvironmentDelete(ctx context.Context, req *v1.EnvironmentDeleteReq) (*v1.EnvironmentDeleteRes, error) {
	err := configService.ConfigCenter().EnvironmentDelete(ctx, req.Id)
	return &v1.EnvironmentDeleteRes{}, err
}

func (c *cConfigCenter) ClusterList(ctx context.Context, req *v1.ClusterListReq) (*v1.ClusterListRes, error) {
	data, err := configService.ConfigCenter().ClusterList(ctx, req.EnvironmentId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ClusterItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ClusterItem{Id: item.Id, EnvironmentId: item.EnvironmentId, Code: item.Code, Name: item.Name, DataCenter: item.DataCenter, Status: item.Status, Sort: item.Sort})
	}
	return &v1.ClusterListRes{Items: items}, nil
}

func (c *cConfigCenter) ClusterSave(ctx context.Context, req *v1.ClusterSaveReq) (*v1.ClusterSaveRes, error) {
	id, err := configService.ConfigCenter().ClusterSave(ctx, model.ConfigCenterClusterSaveInput{
		Id: req.Id, EnvironmentId: req.EnvironmentId, Code: req.Code, Name: req.Name,
		DataCenter: req.DataCenter, Status: req.Status, Sort: req.Sort,
	})
	return &v1.ClusterSaveRes{Id: id}, err
}

func (c *cConfigCenter) ClusterDelete(ctx context.Context, req *v1.ClusterDeleteReq) (*v1.ClusterDeleteRes, error) {
	err := configService.ConfigCenter().ClusterDelete(ctx, req.Id)
	return &v1.ClusterDeleteRes{}, err
}

func (c *cConfigCenter) NamespaceList(ctx context.Context, req *v1.NamespaceListReq) (*v1.NamespaceListRes, error) {
	data, err := configService.ConfigCenter().NamespaceList(ctx, req.ClusterId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.NamespaceItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.NamespaceItem{
			Id: item.Id, AppId: item.AppId, ClusterId: item.ClusterId, Name: item.Name, Format: item.Format,
			IsPublic: item.IsPublic, CurrentReleaseId: item.CurrentReleaseId, CurrentGrayReleaseId: item.CurrentGrayReleaseId,
			DraftVersion: item.DraftVersion, PublishedVersion: item.PublishedVersion, Status: item.Status,
			HasDraftChanges: item.HasDraftChanges,
			Remark:          item.Remark, UpdatedAt: item.UpdatedAt,
		})
	}
	return &v1.NamespaceListRes{Items: items}, nil
}

func (c *cConfigCenter) NamespaceSave(ctx context.Context, req *v1.NamespaceSaveReq) (*v1.NamespaceSaveRes, error) {
	id, err := configService.ConfigCenter().NamespaceSave(ctx, model.ConfigCenterNamespaceSaveInput{
		Id: req.Id, ClusterId: req.ClusterId, Name: req.Name,
		Format: req.Format, IsPublic: req.IsPublic, Status: req.Status, Remark: req.Remark,
	})
	return &v1.NamespaceSaveRes{Id: id}, err
}

func (c *cConfigCenter) NamespaceDelete(ctx context.Context, req *v1.NamespaceDeleteReq) (*v1.NamespaceDeleteRes, error) {
	err := configService.ConfigCenter().NamespaceDelete(ctx, req.Id)
	return &v1.NamespaceDeleteRes{}, err
}

func (c *cConfigCenter) NamespaceLinkList(ctx context.Context, req *v1.NamespaceLinkListReq) (*v1.NamespaceLinkListRes, error) {
	data, err := configService.ConfigCenter().NamespaceLinkList(ctx, req.TargetClusterId)
	if err != nil {
		return nil, err
	}
	return &v1.NamespaceLinkListRes{Items: toNamespaceLinkItems(data)}, nil
}

func (c *cConfigCenter) PublicNamespaceList(ctx context.Context, req *v1.PublicNamespaceListReq) (*v1.PublicNamespaceListRes, error) {
	data, err := configService.ConfigCenter().PublicNamespaceList(ctx, req.TargetClusterId)
	if err != nil {
		return nil, err
	}
	return &v1.PublicNamespaceListRes{Items: toNamespaceLinkItems(data)}, nil
}

func (c *cConfigCenter) NamespaceLinkSave(ctx context.Context, req *v1.NamespaceLinkSaveReq) (*v1.NamespaceLinkSaveRes, error) {
	id, err := configService.ConfigCenter().NamespaceLinkSave(ctx, model.ConfigCenterNamespaceLinkSaveInput{
		Id: req.Id, TargetClusterId: req.TargetClusterId, SourceNamespaceId: req.SourceNamespaceId,
		NamespaceName: req.NamespaceName, Status: req.Status,
	})
	return &v1.NamespaceLinkSaveRes{Id: id}, err
}

func (c *cConfigCenter) NamespaceLinkDelete(ctx context.Context, req *v1.NamespaceLinkDeleteReq) (*v1.NamespaceLinkDeleteRes, error) {
	err := configService.ConfigCenter().NamespaceLinkDelete(ctx, req.Id)
	return &v1.NamespaceLinkDeleteRes{}, err
}

func (c *cConfigCenter) ItemList(ctx context.Context, req *v1.ItemListReq) (*v1.ItemListRes, error) {
	data, err := configService.ConfigCenter().ItemList(ctx, req.NamespaceId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ConfigItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ConfigItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, Key: item.Key, Value: item.Value, ValueType: item.ValueType,
			IsSecret: item.IsSecret, HasValue: item.HasValue, Status: item.Status, Sort: item.Sort,
			Remark: item.Remark, ChangeType: item.ChangeType,
		})
	}
	return &v1.ItemListRes{Items: items}, nil
}

func (c *cConfigCenter) ItemSave(ctx context.Context, req *v1.ItemSaveReq) (*v1.ItemSaveRes, error) {
	id, err := configService.ConfigCenter().ItemSave(ctx, model.ConfigCenterItemSaveInput{
		Id: req.Id, NamespaceId: req.NamespaceId, Key: req.Key, Value: req.Value,
		ValueType: req.ValueType, IsSecret: req.IsSecret, KeepSecret: req.KeepSecret,
		Status: req.Status, Sort: req.Sort, Remark: req.Remark,
	})
	return &v1.ItemSaveRes{Id: id}, err
}

func (c *cConfigCenter) ItemDelete(ctx context.Context, req *v1.ItemDeleteReq) (*v1.ItemDeleteRes, error) {
	err := configService.ConfigCenter().ItemDelete(ctx, req.NamespaceId, req.Ids)
	return &v1.ItemDeleteRes{}, err
}

func (c *cConfigCenter) ItemStatus(ctx context.Context, req *v1.ItemStatusReq) (*v1.ItemStatusRes, error) {
	err := configService.ConfigCenter().ItemStatus(ctx, req.Ids, req.Status)
	return &v1.ItemStatusRes{}, err
}

func (c *cConfigCenter) ItemSyncTargetList(ctx context.Context, req *v1.ItemSyncTargetListReq) (*v1.ItemSyncTargetListRes, error) {
	data, err := configService.ConfigCenter().ItemSyncTargetList(ctx, req.SourceNamespaceId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ItemSyncTarget, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ItemSyncTarget{
			EnvironmentId: item.EnvironmentId, EnvironmentCode: item.EnvironmentCode, EnvironmentName: item.EnvironmentName,
			ClusterId: item.ClusterId, ClusterCode: item.ClusterCode, ClusterName: item.ClusterName, DataCenter: item.DataCenter,
			NamespaceId: item.NamespaceId, NamespaceExists: item.NamespaceExists,
			Available: item.Available, UnavailableReason: item.UnavailableReason,
		})
	}
	return &v1.ItemSyncTargetListRes{Items: items}, nil
}

func (c *cConfigCenter) ItemSync(ctx context.Context, req *v1.ItemSyncReq) (*v1.ItemSyncRes, error) {
	strategy := req.Strategy
	if strategy == "" {
		strategy = "cover"
	}
	data, err := configService.ConfigCenter().ItemSync(ctx, model.ConfigCenterItemSyncInput{
		SourceNamespaceId: req.SourceNamespaceId,
		TargetClusterIds:  req.TargetClusterIds,
		ItemIds:           req.ItemIds,
		Strategy:          strategy,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ItemSyncRes{TargetCount: data.TargetCount, ChangedCount: data.ChangedCount}, nil
}

func (c *cConfigCenter) ItemImport(ctx context.Context, req *v1.ItemImportReq) (*v1.ItemImportRes, error) {
	items := make([]model.ConfigCenterImportItem, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, model.ConfigCenterImportItem{Key: item.Key, Value: item.Value, ValueType: item.ValueType, IsSecret: item.IsSecret, Remark: item.Remark})
	}
	strategy := "ignore"
	if req.Replace {
		strategy = "cover"
	}
	count, err := configService.ConfigCenter().ItemImport(ctx, req.NamespaceId, strategy, items)
	return &v1.ItemImportRes{Count: count}, err
}

func (c *cConfigCenter) ItemExport(ctx context.Context, req *v1.ItemExportReq) (*v1.ItemExportRes, error) {
	data, err := configService.ConfigCenter().ItemExport(ctx, req.NamespaceId)
	if err != nil {
		return nil, err
	}
	items := make([]v1.ImportItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ImportItem{Key: item.Key, Value: item.Value, ValueType: item.ValueType, IsSecret: item.IsSecret, Remark: item.Remark})
	}
	return &v1.ItemExportRes{Items: items}, nil
}

func (c *cConfigCenter) Search(ctx context.Context, req *v1.SearchReq) (*v1.SearchRes, error) {
	data, err := configService.ConfigCenter().Search(ctx, model.ConfigCenterSearchInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		Keyword:               req.Keyword, AppId: req.AppId,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.SearchItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.SearchItem{
			AppId: item.AppId, AppName: item.AppName, Environment: item.Environment, Cluster: item.Cluster,
			NamespaceId: item.NamespaceId, Namespace: item.Namespace, Key: item.Key, Value: item.Value,
			ValueType: item.ValueType, IsSecret: item.IsSecret, LastModified: item.LastModified,
		})
	}
	return &v1.SearchRes{Items: items, Total: data.Total}, nil
}

func (c *cConfigCenter) ReleaseList(ctx context.Context, req *v1.ReleaseListReq) (*v1.ReleaseListRes, error) {
	data, err := configService.ConfigCenter().ReleaseList(ctx, model.ConfigCenterReleaseListInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		AppId:                 req.AppId, EnvironmentId: req.EnvironmentId, NamespaceId: req.NamespaceId,
		Status: req.Status, ReleaseType: req.ReleaseType,
	})
	if err != nil {
		return nil, err
	}
	return &v1.ReleaseListRes{Items: toReleaseItems(data.Items), Total: data.Total}, nil
}

func (c *cConfigCenter) ReleaseDetail(ctx context.Context, req *v1.ReleaseDetailReq) (*v1.ReleaseDetailRes, error) {
	data, err := configService.ConfigCenter().ReleaseDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	diff := make([]v1.ReleaseDiffItem, 0, len(data.Diff))
	for _, item := range data.Diff {
		diff = append(diff, v1.ReleaseDiffItem{Key: item.Key, OldValue: item.OldValue, NewValue: item.NewValue, ValueType: item.ValueType, IsSecret: item.IsSecret, Change: item.Change})
	}
	return &v1.ReleaseDetailRes{Release: toReleaseItems([]model.ConfigCenterReleaseItem{data.Release})[0], Diff: diff}, nil
}

func (c *cConfigCenter) Publish(ctx context.Context, req *v1.PublishReq) (*v1.PublishRes, error) {
	id, status, err := configService.ConfigCenter().Publish(ctx, model.ConfigCenterPublishInput{
		NamespaceId: req.NamespaceId, ExpectedDraftVersion: req.ExpectedDraftVersion,
		Title: req.Title, Comment: req.Comment, ReleaseType: req.ReleaseType,
		GrayRule: model.ConfigCenterGrayRule{IPs: req.GrayRule.IPs, Labels: req.GrayRule.Labels},
	})
	return &v1.PublishRes{Id: id, Status: status}, err
}

func (c *cConfigCenter) Review(ctx context.Context, req *v1.ReviewReq) (*v1.ReviewRes, error) {
	err := configService.ConfigCenter().Review(ctx, model.ConfigCenterReviewInput{ReleaseId: req.ReleaseId, Approve: req.Approve, Comment: req.Comment})
	return &v1.ReviewRes{}, err
}

func (c *cConfigCenter) Rollback(ctx context.Context, req *v1.RollbackReq) (*v1.RollbackRes, error) {
	id, status, err := configService.ConfigCenter().Rollback(ctx, model.ConfigCenterRollbackInput{ReleaseId: req.ReleaseId, Title: req.Title, Comment: req.Comment})
	return &v1.RollbackRes{Id: id, Status: status}, err
}

func (c *cConfigCenter) StopGray(ctx context.Context, req *v1.StopGrayReq) (*v1.StopGrayRes, error) {
	err := configService.ConfigCenter().StopGrayRelease(ctx, req.ReleaseId)
	return &v1.StopGrayRes{}, err
}

func (c *cConfigCenter) AccessKeyList(ctx context.Context, req *v1.AccessKeyListReq) (*v1.AccessKeyListRes, error) {
	data, err := configService.ConfigCenter().AccessKeyList(ctx, req.AppId, req.EnvironmentId)
	if err != nil {
		return nil, err
	}
	return &v1.AccessKeyListRes{Items: toAccessKeyItems(data)}, nil
}

func (c *cConfigCenter) AccessKeyCreate(ctx context.Context, req *v1.AccessKeyCreateReq) (*v1.AccessKeyCreateRes, error) {
	item, token, err := configService.ConfigCenter().AccessKeyCreate(ctx, model.ConfigCenterAccessKeyCreateInput{
		AppId: req.AppId, EnvironmentId: req.EnvironmentId, Name: req.Name, APIRoleId: req.APIRoleId,
		NamespaceScopes: req.NamespaceScopes, ExpiresAt: req.ExpiresAt,
	})
	if err != nil {
		return nil, err
	}
	return &v1.AccessKeyCreateRes{Item: toAccessKeyItems([]model.ConfigCenterAccessKeyItem{item})[0], Token: token}, nil
}

func (c *cConfigCenter) AccessKeyStatus(ctx context.Context, req *v1.AccessKeyStatusReq) (*v1.AccessKeyStatusRes, error) {
	err := configService.ConfigCenter().AccessKeySetStatus(ctx, req.Ids, req.Status)
	return &v1.AccessKeyStatusRes{}, err
}

func (c *cConfigCenter) AccessKeyDelete(ctx context.Context, req *v1.AccessKeyDeleteReq) (*v1.AccessKeyDeleteRes, error) {
	err := configService.ConfigCenter().AccessKeyDelete(ctx, req.Ids)
	return &v1.AccessKeyDeleteRes{}, err
}

func (c *cConfigCenter) InstanceList(ctx context.Context, req *v1.InstanceListReq) (*v1.InstanceListRes, error) {
	data, err := configService.ConfigCenter().InstanceList(ctx, model.ConfigCenterInstanceListInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		AppId:                 req.AppId, EnvironmentId: req.EnvironmentId, Keyword: req.Keyword,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.InstanceItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.InstanceItem{
			Id: item.Id, AppId: item.AppId, AppCode: item.AppCode, EnvironmentCode: item.EnvironmentCode,
			ClusterName: item.ClusterName, DataCenter: item.DataCenter, NamespaceName: item.NamespaceName, KeyId: item.KeyId,
			ClientIp: item.ClientIp, Labels: item.Labels, ReleaseKey: item.ReleaseKey, LastSeenAt: item.LastSeenAt,
		})
	}
	return &v1.InstanceListRes{Items: items, Total: data.Total}, nil
}

func toNamespaceLinkItems(data []model.ConfigCenterNamespaceLinkItem) []v1.NamespaceLinkItem {
	items := make([]v1.NamespaceLinkItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.NamespaceLinkItem{
			Id: item.Id, TargetClusterId: item.TargetClusterId, SourceNamespaceId: item.SourceNamespaceId,
			NamespaceName: item.NamespaceName, SourceAppId: item.SourceAppId, SourceAppName: item.SourceAppName,
			SourceNamespaceName: item.SourceNamespaceName, Status: item.Status,
		})
	}
	return items
}

func toReleaseItems(data []model.ConfigCenterReleaseItem) []v1.ReleaseItem {
	items := make([]v1.ReleaseItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.ReleaseItem{
			Id: item.Id, NamespaceId: item.NamespaceId, AppId: item.AppId, AppName: item.AppName,
			Environment: item.Environment, Cluster: item.Cluster, Namespace: item.Namespace,
			ReleaseKey: item.ReleaseKey, Version: item.Version, Title: item.Title, Comment: item.Comment,
			ReleaseType: item.ReleaseType, Status: item.Status, RequestedBy: item.RequestedBy,
			RequestedName: item.RequestedName, ReviewedBy: item.ReviewedBy, ReviewedName: item.ReviewedName,
			ReviewComment: item.ReviewComment, GrayRule: v1.GrayRule{IPs: item.GrayRule.IPs, Labels: item.GrayRule.Labels},
			RequestedAt: item.RequestedAt, ReviewedAt: item.ReviewedAt, PublishedAt: item.PublishedAt,
		})
	}
	return items
}

func toAccessKeyItems(data []model.ConfigCenterAccessKeyItem) []v1.AccessKeyItem {
	items := make([]v1.AccessKeyItem, 0, len(data))
	for _, item := range data {
		items = append(items, v1.AccessKeyItem{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, AppId: item.AppId, AppCode: item.AppCode, AppName: item.AppName,
			EnvironmentId: item.EnvironmentId, EnvironmentCode: item.EnvironmentCode,
			KeyId: item.KeyId, Name: item.Name, NamespaceScopes: item.NamespaceScopes, APIRoleId: item.APIRoleId, APIRoleName: item.APIRoleName,
			Status: item.Status, ExpiresAt: item.ExpiresAt, LastUsedAt: item.LastUsedAt,
		})
	}
	return items
}

func (c *cConfigCenter) AccessKeyBindRole(ctx context.Context, req *v1.AccessKeyBindRoleReq) (*v1.AccessKeyBindRoleRes, error) {
	if err := configService.ConfigCenter().AccessKeyBindRole(ctx, req.Id, req.APIRoleId); err != nil {
		return nil, err
	}
	return &v1.AccessKeyBindRoleRes{}, nil
}
