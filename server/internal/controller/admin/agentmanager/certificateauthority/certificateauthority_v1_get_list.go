package certificateauthority

import (
	"context"

	"vogo/api/admin/agentmanager/certificateauthority/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/listfilter"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskCA", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	data, err := c.agentManagerSvc.CertificateAuthorityList(ctx, agentmodel.CertificateAuthorityListInput{
		PageInput:     agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		EnvironmentId: req.EnvironmentId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, EnvironmentId: item.RuntimeEnvironmentId, EnvironmentCode: item.EnvironmentCode,
			EnvironmentName: item.EnvironmentName, Name: item.Name, CertificatePem: item.CertificatePem,
			Fingerprint: item.Fingerprint, SerialNumber: item.SerialNumber, NotBefore: item.NotBefore,
			NotAfter: item.NotAfter, Status: item.Status, PrivateKeyConfigured: item.PrivateKeyConfigured,
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total}, nil
}
