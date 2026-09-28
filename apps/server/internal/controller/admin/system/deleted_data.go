package system

import (
	"context"

	api "vogo/api/admin/system"
	"vogo/internal/model"
	recycleservice "vogo/internal/service/system/recycle"
)

var DeletedData = cDeletedData{}

type cDeletedData struct{}

func (c *cDeletedData) List(ctx context.Context, req *api.DeletedDataListReq) (*api.DeletedDataListRes, error) {
	output, err := recycleservice.DeletedData().List(ctx, &model.DeletedDataListInput{
		Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keyword: req.Keyword, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]api.DeletedDataItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, api.DeletedDataItem{Id: item.Id, Values: item.Values, DeletedAt: item.DeletedAt, DeletedBy: item.DeletedBy, RestoreBlockedReason: item.RestoreBlockedReason, PurgeBlockedReason: item.PurgeBlockedReason})
	}
	return &api.DeletedDataListRes{Items: items, Total: output.Total}, nil
}

func (c *cDeletedData) Preview(ctx context.Context, req *api.DeletedDataPreviewReq) (*api.DeletedDataPreviewRes, error) {
	output, err := recycleservice.DeletedData().Preview(ctx, &model.DeletedDataMutationInput{Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keys: req.Ids}, req.Action)
	if err != nil {
		return nil, err
	}
	return &api.DeletedDataPreviewRes{Records: output.Records, RelatedCount: output.RelatedCount, Deferred: output.Deferred}, nil
}

func (c *cDeletedData) Restore(ctx context.Context, req *api.DeletedDataRestoreReq) (*api.DeletedDataRestoreRes, error) {
	err := recycleservice.DeletedData().Restore(ctx, &model.DeletedDataMutationInput{Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keys: req.Ids})
	return &api.DeletedDataRestoreRes{}, err
}

func (c *cDeletedData) Purge(ctx context.Context, req *api.DeletedDataPurgeReq) (*api.DeletedDataPurgeRes, error) {
	err := recycleservice.DeletedData().Purge(ctx, &model.DeletedDataMutationInput{Resource: req.Resource, TargetTenantId: req.TargetTenantId, Keys: req.Ids})
	return &api.DeletedDataPurgeRes{}, err
}
