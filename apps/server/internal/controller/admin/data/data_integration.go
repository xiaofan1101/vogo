package data

import (
	"context"

	v1 "vogo/api/admin/data"
	"vogo/internal/model"
	"vogo/internal/service"
)

var DataIntegration = cDataIntegration{}

type cDataIntegration struct{}

func (c *cDataIntegration) DataSourceList(ctx context.Context, req *v1.DataIntegrationSourceListReq) (res *v1.DataIntegrationSourceListRes, err error) {
	return service.DataIntegration().DataSourceList(ctx, req)
}

func (c *cDataIntegration) DataSourceEdit(ctx context.Context, req *v1.DataIntegrationSourceEditReq) (res *v1.DataIntegrationSourceEditRes, err error) {
	return service.DataIntegration().DataSourceEdit(ctx, req)
}

func (c *cDataIntegration) DataSourceDelete(ctx context.Context, req *v1.DataIntegrationSourceDeleteReq) (res *v1.DataIntegrationSourceDeleteRes, err error) {
	err = service.DataIntegration().DataSourceDelete(ctx, req.Ids)
	return &v1.DataIntegrationSourceDeleteRes{}, err
}

func (c *cDataIntegration) DataSourceStatus(ctx context.Context, req *v1.DataIntegrationSourceStatusReq) (res *v1.DataIntegrationSourceStatusRes, err error) {
	err = service.DataIntegration().SetDataSourceStatus(ctx, req.Id, req.Status)
	return &v1.DataIntegrationSourceStatusRes{}, err
}

func (c *cDataIntegration) DataSourceTest(ctx context.Context, req *v1.DataIntegrationSourceTestReq) (res *v1.DataIntegrationSourceTestRes, err error) {
	return service.DataIntegration().DataSourceTest(ctx, req)
}

func (c *cDataIntegration) CleanTaskList(ctx context.Context, req *v1.DataIntegrationCleanTaskListReq) (res *v1.DataIntegrationCleanTaskListRes, err error) {
	return service.DataIntegration().CleanTaskList(ctx, req)
}

func (c *cDataIntegration) CleanTaskEdit(ctx context.Context, req *v1.DataIntegrationCleanTaskEditReq) (res *v1.DataIntegrationCleanTaskEditRes, err error) {
	return service.DataIntegration().CleanTaskEdit(ctx, req)
}

func (c *cDataIntegration) CleanTaskDelete(ctx context.Context, req *v1.DataIntegrationCleanTaskDeleteReq) (res *v1.DataIntegrationCleanTaskDeleteRes, err error) {
	err = service.DataIntegration().CleanTaskDelete(ctx, req)
	return &v1.DataIntegrationCleanTaskDeleteRes{}, err
}

func (c *cDataIntegration) CleanTaskStatus(ctx context.Context, req *v1.DataIntegrationCleanTaskStatusReq) (res *v1.DataIntegrationCleanTaskStatusRes, err error) {
	err = service.DataIntegration().SetCleanTaskStatus(ctx, req)
	return &v1.DataIntegrationCleanTaskStatusRes{}, err
}

func (c *cDataIntegration) CleanTaskTest(ctx context.Context, req *v1.DataIntegrationCleanTaskTestReq) (res *v1.DataIntegrationCleanTaskTestRes, err error) {
	return service.DataIntegration().CleanTaskTest(ctx, req)
}

func (c *cDataIntegration) CleanTaskSample(ctx context.Context, req *v1.DataIntegrationCleanTaskSampleReq) (res *v1.DataIntegrationCleanTaskSampleRes, err error) {
	return service.DataIntegration().CleanTaskSample(ctx, req)
}

func (c *cDataIntegration) SinkList(ctx context.Context, req *v1.DataIntegrationSinkListReq) (res *v1.DataIntegrationSinkListRes, err error) {
	return service.DataIntegration().SinkList(ctx, req)
}

func (c *cDataIntegration) SinkEdit(ctx context.Context, req *v1.DataIntegrationSinkEditReq) (res *v1.DataIntegrationSinkEditRes, err error) {
	return service.DataIntegration().SinkEdit(ctx, req)
}

func (c *cDataIntegration) SinkDelete(ctx context.Context, req *v1.DataIntegrationSinkDeleteReq) (res *v1.DataIntegrationSinkDeleteRes, err error) {
	err = service.DataIntegration().SinkDelete(ctx, req.Ids)
	return &v1.DataIntegrationSinkDeleteRes{}, err
}

func (c *cDataIntegration) SinkStatus(ctx context.Context, req *v1.DataIntegrationSinkStatusReq) (res *v1.DataIntegrationSinkStatusRes, err error) {
	err = service.DataIntegration().SetSinkStatus(ctx, req.Id, req.Status)
	return &v1.DataIntegrationSinkStatusRes{}, err
}

func (c *cDataIntegration) SinkTest(ctx context.Context, req *v1.DataIntegrationSinkTestReq) (res *v1.DataIntegrationSinkTestRes, err error) {
	return service.DataIntegration().SinkTest(ctx, req)
}

func (c *cDataIntegration) FieldTemplateList(ctx context.Context, req *v1.DataIntegrationFieldTemplateListReq) (res v1.DataIntegrationFieldTemplateListRes, err error) {
	return service.DataIntegration().FieldTemplates(ctx, req)
}

func (c *cDataIntegration) FieldTemplateEdit(ctx context.Context, req *v1.DataIntegrationFieldTemplateEditReq) (res *v1.DataIntegrationFieldTemplateEditRes, err error) {
	return service.DataIntegration().FieldTemplateEdit(ctx, req)
}

func (c *cDataIntegration) FieldTemplateDelete(ctx context.Context, req *v1.DataIntegrationFieldTemplateDeleteReq) (res *v1.DataIntegrationFieldTemplateDeleteRes, err error) {
	err = service.DataIntegration().FieldTemplateDelete(ctx, req.Ids)
	return &v1.DataIntegrationFieldTemplateDeleteRes{}, err
}

func (c *cDataIntegration) FieldTemplateStatus(ctx context.Context, req *v1.DataIntegrationFieldTemplateStatusReq) (res *v1.DataIntegrationFieldTemplateStatusRes, err error) {
	err = service.DataIntegration().SetFieldTemplateStatus(ctx, req.Id, req.Status)
	return &v1.DataIntegrationFieldTemplateStatusRes{}, err
}

func (c *cDataIntegration) Ingest(ctx context.Context, req *v1.DataIntegrationIngestReq) (res *v1.DataIntegrationIngestRes, err error) {
	return service.DataIntegration().Ingest(ctx, req)
}

func (c *cDataIntegration) AgentEnroll(ctx context.Context, req *v1.DataIntegrationAgentEnrollReq) (res *v1.DataIntegrationAgentEnrollRes, err error) {
	data, err := service.DataIntegration().AgentEnroll(ctx, model.AgentEnrollInput{
		AgentId:      req.AgentId,
		Hostname:     req.Hostname,
		Capabilities: req.Capabilities,
		EnrollToken:  req.EnrollToken,
		CsrPem:       req.CsrPem,
	})
	if err != nil {
		return nil, err
	}
	return &v1.DataIntegrationAgentEnrollRes{
		AgentId:          data.AgentId,
		CertificatePem:   data.CertificatePem,
		CaCertificatePem: data.CaCertificatePem,
		Fingerprint:      data.Fingerprint,
		DispatchAllowed:  data.DispatchAllowed,
		Capabilities:     data.Capabilities,
		AllowedIpCidrs:   data.AllowedIpCidrs,
	}, nil
}
