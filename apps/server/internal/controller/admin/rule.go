package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Rule = cRule{}
var DataIntegration = cDataIntegration{}

type cRule struct{}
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

func (c *cRule) OutputRouteList(ctx context.Context, req *v1.RuleOutputRouteListReq) (res *v1.RuleOutputRouteListRes, err error) {
	return service.Rule().OutputRouteList(ctx, req)
}

func (c *cRule) OutputRouteEdit(ctx context.Context, req *v1.RuleOutputRouteEditReq) (res *v1.RuleOutputRouteEditRes, err error) {
	return service.Rule().OutputRouteEdit(ctx, req)
}

func (c *cRule) OutputRouteDelete(ctx context.Context, req *v1.RuleOutputRouteDeleteReq) (res *v1.RuleOutputRouteDeleteRes, err error) {
	err = service.Rule().OutputRouteDelete(ctx, req.Ids)
	return &v1.RuleOutputRouteDeleteRes{}, err
}

func (c *cRule) OutputRouteStatus(ctx context.Context, req *v1.RuleOutputRouteStatusReq) (res *v1.RuleOutputRouteStatusRes, err error) {
	err = service.Rule().SetOutputRouteStatus(ctx, req.Id, req.Status)
	return &v1.RuleOutputRouteStatusRes{}, err
}

func (c *cRule) Ingest(ctx context.Context, req *v1.RuleIngestReq) (res *v1.RuleIngestRes, err error) {
	return service.Rule().Ingest(ctx, req)
}

func (c *cRule) SetList(ctx context.Context, req *v1.RuleSetListReq) (res *v1.RuleSetListRes, err error) {
	return service.Rule().SetList(ctx, req)
}

func (c *cRule) SetEdit(ctx context.Context, req *v1.RuleSetEditReq) (res *v1.RuleSetEditRes, err error) {
	return service.Rule().SetEdit(ctx, req)
}

func (c *cRule) SetDelete(ctx context.Context, req *v1.RuleSetDeleteReq) (res *v1.RuleSetDeleteRes, err error) {
	err = service.Rule().SetDelete(ctx, req.Ids)
	return &v1.RuleSetDeleteRes{}, err
}

func (c *cRule) SetStatus(ctx context.Context, req *v1.RuleSetStatusReq) (res *v1.RuleSetStatusRes, err error) {
	err = service.Rule().SetSetStatus(ctx, req.Id, req.Status)
	return &v1.RuleSetStatusRes{}, err
}

func (c *cRule) List(ctx context.Context, req *v1.RuleListReq) (res *v1.RuleListRes, err error) {
	return service.Rule().List(ctx, req)
}

func (c *cRule) Edit(ctx context.Context, req *v1.RuleEditReq) (res *v1.RuleEditRes, err error) {
	return service.Rule().Edit(ctx, req)
}

func (c *cRule) Delete(ctx context.Context, req *v1.RuleDeleteReq) (res *v1.RuleDeleteRes, err error) {
	err = service.Rule().Delete(ctx, req.Ids)
	return &v1.RuleDeleteRes{}, err
}

func (c *cRule) Status(ctx context.Context, req *v1.RuleStatusReq) (res *v1.RuleStatusRes, err error) {
	err = service.Rule().SetStatus(ctx, req.Id, req.Status)
	return &v1.RuleStatusRes{}, err
}

func (c *cRule) Test(ctx context.Context, req *v1.RuleTestReq) (res *v1.RuleTestRes, err error) {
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

func (c *cRule) ActionList(ctx context.Context, req *v1.RuleActionListReq) (res v1.RuleActionListRes, err error) {
	return service.Rule().ActionDefinitions(ctx, req)
}

func (c *cRule) ActionEdit(ctx context.Context, req *v1.RuleActionEditReq) (res *v1.RuleActionEditRes, err error) {
	return service.Rule().ActionDefinitionEdit(ctx, req)
}

func (c *cRule) ActionDelete(ctx context.Context, req *v1.RuleActionDeleteReq) (res *v1.RuleActionDeleteRes, err error) {
	err = service.Rule().ActionDefinitionDelete(ctx, req.Ids)
	return &v1.RuleActionDeleteRes{}, err
}

func (c *cRule) ActionStatus(ctx context.Context, req *v1.RuleActionStatusReq) (res *v1.RuleActionStatusRes, err error) {
	err = service.Rule().SetActionDefinitionStatus(ctx, req.Id, req.Status)
	return &v1.RuleActionStatusRes{}, err
}

func (c *cRule) LogList(ctx context.Context, req *v1.RuleLogListReq) (res *v1.RuleLogListRes, err error) {
	return service.Rule().LogList(ctx, req)
}

func (c *cRule) IngestLogList(ctx context.Context, req *v1.RuleIngestLogListReq) (res *v1.RuleIngestLogListRes, err error) {
	return service.Rule().IngestLogList(ctx, req)
}

func (c *cRule) OutputLogList(ctx context.Context, req *v1.RuleOutputLogListReq) (res *v1.RuleOutputLogListRes, err error) {
	return service.Rule().OutputLogList(ctx, req)
}

func (c *cRule) EventQueueList(ctx context.Context, req *v1.RuleEventQueueListReq) (res *v1.RuleEventQueueListRes, err error) {
	return service.Rule().EventQueueList(ctx, req)
}

func (c *cRule) EventQueueRetry(ctx context.Context, req *v1.RuleEventQueueRetryReq) (res *v1.RuleEventQueueRetryRes, err error) {
	err = service.Rule().EventQueueRetry(ctx, req.Ids)
	return &v1.RuleEventQueueRetryRes{}, err
}

func (c *cRule) RuntimeStats(ctx context.Context, req *v1.RuleRuntimeStatsReq) (res *v1.RuleRuntimeStatsRes, err error) {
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
