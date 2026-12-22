package renewrecords

import (
	renewrecordsv1 "vogo/api/admin/tenant/renewrecords/v1"
	"vogo/internal/model"
)

func tenantRenewRecordListInput(req *renewrecordsv1.GetListReq) *model.TenantRenewRecordListInput {
	return &model.TenantRenewRecordListInput{TenantId: req.TenantId, Page: req.Page, PageSize: req.PageSize}
}

func TenantRenewRecordListResponse(output *model.TenantRenewRecordListOutput) *renewrecordsv1.GetListRes {
	items := make([]renewrecordsv1.Item, len(output.Items))
	for i, item := range output.Items {
		items[i] = renewrecordsv1.Item{
			Id: item.Id, TenantId: item.TenantId, Source: item.Source, OrderNo: item.OrderNo,
			OldExpireAt: item.OldExpireAt, NewExpireAt: item.NewExpireAt,
			OperatorId: item.OperatorId, OperatorName: item.OperatorName, Remark: item.Remark, CreatedAt: item.CreatedAt,
		}
	}
	return &renewrecordsv1.GetListRes{Items: items, Total: output.Total}
}
