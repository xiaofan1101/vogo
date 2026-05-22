package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Strategy = cStrategy{}
var DataIntegration = cDataIntegration{}

type cStrategy struct{}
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

func (c *cDataIntegration) OutputSourceList(ctx context.Context, req *v1.DataIntegrationOutputSourceListReq) (res *v1.DataIntegrationOutputSourceListRes, err error) {
	return service.DataIntegration().OutputSourceList(ctx, req)
}

func (c *cDataIntegration) OutputSourceEdit(ctx context.Context, req *v1.DataIntegrationOutputSourceEditReq) (res *v1.DataIntegrationOutputSourceEditRes, err error) {
	return service.DataIntegration().OutputSourceEdit(ctx, req)
}

func (c *cDataIntegration) OutputSourceDelete(ctx context.Context, req *v1.DataIntegrationOutputSourceDeleteReq) (res *v1.DataIntegrationOutputSourceDeleteRes, err error) {
	err = service.DataIntegration().OutputSourceDelete(ctx, req.Ids)
	return &v1.DataIntegrationOutputSourceDeleteRes{}, err
}

func (c *cDataIntegration) OutputSourceStatus(ctx context.Context, req *v1.DataIntegrationOutputSourceStatusReq) (res *v1.DataIntegrationOutputSourceStatusRes, err error) {
	err = service.DataIntegration().SetOutputSourceStatus(ctx, req.Id, req.Status)
	return &v1.DataIntegrationOutputSourceStatusRes{}, err
}

func (c *cDataIntegration) OutputSourceTest(ctx context.Context, req *v1.DataIntegrationOutputSourceTestReq) (res *v1.DataIntegrationOutputSourceTestRes, err error) {
	return service.DataIntegration().OutputSourceTest(ctx, req)
}

func (c *cDataIntegration) Ingest(ctx context.Context, req *v1.DataIntegrationIngestReq) (res *v1.DataIntegrationIngestRes, err error) {
	return service.DataIntegration().Ingest(ctx, req)
}

func (c *cStrategy) SetList(ctx context.Context, req *v1.StrategySetListReq) (res *v1.StrategySetListRes, err error) {
	return service.Rule().SetList(ctx, req)
}

func (c *cStrategy) SetEdit(ctx context.Context, req *v1.StrategySetEditReq) (res *v1.StrategySetEditRes, err error) {
	return service.Rule().SetEdit(ctx, req)
}

func (c *cStrategy) SetDelete(ctx context.Context, req *v1.StrategySetDeleteReq) (res *v1.StrategySetDeleteRes, err error) {
	err = service.Rule().SetDelete(ctx, req.Ids)
	return &v1.StrategySetDeleteRes{}, err
}

func (c *cStrategy) SetStatus(ctx context.Context, req *v1.StrategySetStatusReq) (res *v1.StrategySetStatusRes, err error) {
	err = service.Rule().SetSetStatus(ctx, req.Id, req.Status)
	return &v1.StrategySetStatusRes{}, err
}

func (c *cStrategy) List(ctx context.Context, req *v1.StrategyListReq) (res *v1.StrategyListRes, err error) {
	return service.Rule().List(ctx, req)
}

func (c *cStrategy) Edit(ctx context.Context, req *v1.StrategyEditReq) (res *v1.StrategyEditRes, err error) {
	return service.Rule().Edit(ctx, req)
}

func (c *cStrategy) Delete(ctx context.Context, req *v1.StrategyDeleteReq) (res *v1.StrategyDeleteRes, err error) {
	err = service.Rule().Delete(ctx, req.Ids)
	return &v1.StrategyDeleteRes{}, err
}

func (c *cStrategy) Status(ctx context.Context, req *v1.StrategyStatusReq) (res *v1.StrategyStatusRes, err error) {
	err = service.Rule().SetStatus(ctx, req.Id, req.Status)
	return &v1.StrategyStatusRes{}, err
}

func (c *cStrategy) Test(ctx context.Context, req *v1.StrategyTestReq) (res *v1.StrategyTestRes, err error) {
	return service.Rule().Test(ctx, req)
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

func (c *cStrategy) ActionList(ctx context.Context, req *v1.StrategyActionListReq) (res v1.StrategyActionListRes, err error) {
	return service.Rule().ActionDefinitions(ctx, req)
}

func (c *cStrategy) ActionEdit(ctx context.Context, req *v1.StrategyActionEditReq) (res *v1.StrategyActionEditRes, err error) {
	return service.Rule().ActionDefinitionEdit(ctx, req)
}

func (c *cStrategy) ActionDelete(ctx context.Context, req *v1.StrategyActionDeleteReq) (res *v1.StrategyActionDeleteRes, err error) {
	err = service.Rule().ActionDefinitionDelete(ctx, req.Ids)
	return &v1.StrategyActionDeleteRes{}, err
}

func (c *cStrategy) ActionStatus(ctx context.Context, req *v1.StrategyActionStatusReq) (res *v1.StrategyActionStatusRes, err error) {
	err = service.Rule().SetActionDefinitionStatus(ctx, req.Id, req.Status)
	return &v1.StrategyActionStatusRes{}, err
}

func (c *cStrategy) LogList(ctx context.Context, req *v1.StrategyLogListReq) (res *v1.StrategyLogListRes, err error) {
	return service.Rule().LogList(ctx, req)
}

func (c *cStrategy) IngestLogList(ctx context.Context, req *v1.StrategyIngestLogListReq) (res *v1.StrategyIngestLogListRes, err error) {
	return service.Rule().IngestLogList(ctx, req)
}

func (c *cStrategy) OutputLogList(ctx context.Context, req *v1.StrategyOutputLogListReq) (res *v1.StrategyOutputLogListRes, err error) {
	return service.Rule().OutputLogList(ctx, req)
}

func (c *cStrategy) EventQueueList(ctx context.Context, req *v1.StrategyEventQueueListReq) (res *v1.StrategyEventQueueListRes, err error) {
	return service.Rule().EventQueueList(ctx, req)
}

func (c *cStrategy) EventQueueRetry(ctx context.Context, req *v1.StrategyEventQueueRetryReq) (res *v1.StrategyEventQueueRetryRes, err error) {
	err = service.Rule().EventQueueRetry(ctx, req.Ids)
	return &v1.StrategyEventQueueRetryRes{}, err
}

func (c *cStrategy) RuntimeStats(ctx context.Context, req *v1.StrategyRuntimeStatsReq) (res *v1.StrategyRuntimeStatsRes, err error) {
	return service.Rule().RuntimeStats(ctx, req)
}

func (c *cDataIntegration) AgentList(ctx context.Context, req *v1.DataIntegrationAgentListReq) (res *v1.DataIntegrationAgentListRes, err error) {
	return service.DataIntegration().AgentList(ctx, req)
}

func (c *cDataIntegration) AgentFieldList(ctx context.Context, req *v1.DataIntegrationAgentFieldListReq) (res *v1.DataIntegrationAgentFieldListRes, err error) {
	return service.DataIntegration().AgentFieldList(ctx, req)
}

func (c *cDataIntegration) CleanTaskSample(ctx context.Context, req *v1.DataIntegrationCleanTaskSampleReq) (res *v1.DataIntegrationCleanTaskSampleRes, err error) {
	return service.DataIntegration().CleanTaskSample(ctx, req)
}

func (c *cDataIntegration) AgentTaskList(ctx context.Context, req *v1.DataIntegrationAgentTaskListReq) (res *v1.DataIntegrationAgentTaskListRes, err error) {
	return service.DataIntegration().AgentTaskList(ctx, req)
}

func (c *cDataIntegration) AgentShardList(ctx context.Context, req *v1.DataIntegrationAgentShardListReq) (res *v1.DataIntegrationAgentShardListRes, err error) {
	return service.DataIntegration().AgentShardList(ctx, req)
}
