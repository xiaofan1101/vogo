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

func (c *cDataIntegration) Ingest(ctx context.Context, req *v1.DataIntegrationIngestReq) (res *v1.DataIntegrationIngestRes, err error) {
	return service.DataIntegration().Ingest(ctx, req)
}

func (c *cDataIntegration) AgentEnroll(ctx context.Context, req *v1.DataIntegrationAgentEnrollReq) (res *v1.DataIntegrationAgentEnrollRes, err error) {
	return service.DataIntegration().AgentEnroll(ctx, req)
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

func (c *cStrategy) EventSchemaList(ctx context.Context, req *v1.StrategyEventSchemaListReq) (res v1.StrategyEventSchemaListRes, err error) {
	return service.Rule().FieldTemplates(ctx, &v1.DataIntegrationFieldTemplateListReq{
		EventType: req.EventType,
		Keyword:   req.Keyword,
		Status:    req.Status,
	})
}

func (c *cStrategy) EventSchemaEdit(ctx context.Context, req *v1.StrategyEventSchemaEditReq) (res *v1.StrategyEventSchemaEditRes, err error) {
	return service.Rule().FieldTemplateEdit(ctx, &v1.DataIntegrationFieldTemplateEditReq{
		Id:        req.Id,
		Scope:     req.Scope,
		EventType: req.EventType,
		Title:     req.Title,
		Fields:    req.Fields,
		Examples:  req.Examples,
		Status:    req.Status,
		Remark:    req.Remark,
	})
}

func (c *cStrategy) EventSchemaDelete(ctx context.Context, req *v1.StrategyEventSchemaDeleteReq) (res *v1.StrategyEventSchemaDeleteRes, err error) {
	err = service.Rule().FieldTemplateDelete(ctx, req.Ids)
	return &v1.StrategyEventSchemaDeleteRes{}, err
}

func (c *cStrategy) EventSchemaStatus(ctx context.Context, req *v1.StrategyEventSchemaStatusReq) (res *v1.StrategyEventSchemaStatusRes, err error) {
	err = service.Rule().SetFieldTemplateStatus(ctx, req.Id, req.Status)
	return &v1.StrategyEventSchemaStatusRes{}, err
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
