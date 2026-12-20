package release

import (
	"context"

	"vogo/api/admin/configcenter/release/v1"
	"vogo/internal/model"
	configService "vogo/internal/service/configcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.configCenterSvc.ReleaseList(ctx, model.ConfigCenterReleaseListInput{
		ConfigCenterPageInput: model.ConfigCenterPageInput{Page: req.Page, PageSize: req.PageSize},
		AppId:                 req.AppId, EnvironmentId: req.EnvironmentId, NamespaceId: req.NamespaceId,
		Status: req.Status, ReleaseType: req.ReleaseType,
	})
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: toReleaseItems(data.Items), Total: data.Total, RetainedPerNamespace: configService.ReleaseRetainedPerNamespace}, nil
}
