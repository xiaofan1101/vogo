package tenant

import (
	"context"

	v1 "vogo/api/admin/tenant"
	"vogo/internal/model"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/utility/viewtime"
)

func (c *cTenantBackup) MemberRestoreCreate(ctx context.Context, req *v1.TenantMemberRestoreCreateReq) (res *v1.TenantMemberRestoreCreateRes, err error) {
	output, err := tenantbackup.TenantBackup().CreateMemberRestore(ctx, &model.TenantMemberRestoreCreateInput{
		BackupId: req.BackupId, Scope: req.Scope, MemberIds: req.MemberIds,
	})
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberRestoreCreateRes{Id: output.Id}, nil
}

func (c *cTenantBackup) MemberRestoreList(ctx context.Context, req *v1.TenantMemberRestoreListReq) (res *v1.TenantMemberRestoreListRes, err error) {
	output, err := tenantbackup.TenantBackup().ListMemberRestores(ctx, &model.TenantMemberRestoreListInput{
		BackupId: req.BackupId, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.TenantMemberRestoreItem, len(output.Items))
	for i, item := range output.Items {
		items[i] = tenantMemberRestoreItem(item)
	}
	return &v1.TenantMemberRestoreListRes{Items: items, Total: output.Total}, nil
}

func (c *cTenantBackup) MemberRestoreDetail(ctx context.Context, req *v1.TenantMemberRestoreDetailReq) (res *v1.TenantMemberRestoreDetailRes, err error) {
	output, err := tenantbackup.TenantBackup().MemberRestoreDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	skips := make([]v1.TenantMemberRestoreSkip, len(output.Skips))
	for i, skip := range output.Skips {
		skips[i] = v1.TenantMemberRestoreSkip{MemberId: skip.MemberId, Column: skip.Column, Reason: skip.Reason}
	}
	return &v1.TenantMemberRestoreDetailRes{TenantMemberRestoreItem: tenantMemberRestoreItem(output.TenantMemberRestoreItem), MemberIds: output.MemberIds, Skips: skips}, nil
}

func tenantMemberRestoreItem(item model.TenantMemberRestoreItem) v1.TenantMemberRestoreItem {
	return v1.TenantMemberRestoreItem{
		Id: item.Id, TenantId: item.TenantId, BackupId: item.BackupId, Scope: item.Scope, Status: item.Status,
		MemberCount: item.MemberCount, TotalCount: item.TotalCount, ProcessedCount: item.ProcessedCount,
		RestoredCount: item.RestoredCount, SkippedCount: item.SkippedCount, Attempts: item.Attempts, Error: item.Error,
		CreatedBy: item.CreatedBy, CreatedByName: item.CreatedByName, CreatedAt: viewtime.Format(item.CreatedAt), StartedAt: viewtime.Format(item.StartedAt), FinishedAt: viewtime.Format(item.FinishedAt),
	}
}
