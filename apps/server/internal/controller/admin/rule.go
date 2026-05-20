package admin

import (
	"context"

	v1 "vogo/api/admin/v1"
	"vogo/internal/service"
)

var Rule = cRule{}

type cRule struct{}

func (c *cRule) DataSourceList(ctx context.Context, req *v1.RuleDataSourceListReq) (res *v1.RuleDataSourceListRes, err error) {
	return service.Rule().DataSourceList(ctx, req)
}

func (c *cRule) DataSourceEdit(ctx context.Context, req *v1.RuleDataSourceEditReq) (res *v1.RuleDataSourceEditRes, err error) {
	return service.Rule().DataSourceEdit(ctx, req)
}

func (c *cRule) DataSourceDelete(ctx context.Context, req *v1.RuleDataSourceDeleteReq) (res *v1.RuleDataSourceDeleteRes, err error) {
	err = service.Rule().DataSourceDelete(ctx, req.Ids)
	return &v1.RuleDataSourceDeleteRes{}, err
}

func (c *cRule) DataSourceStatus(ctx context.Context, req *v1.RuleDataSourceStatusReq) (res *v1.RuleDataSourceStatusRes, err error) {
	err = service.Rule().SetDataSourceStatus(ctx, req.Id, req.Status)
	return &v1.RuleDataSourceStatusRes{}, err
}

func (c *cRule) DataSourceTest(ctx context.Context, req *v1.RuleDataSourceTestReq) (res *v1.RuleDataSourceTestRes, err error) {
	return service.Rule().DataSourceTest(ctx, req)
}

func (c *cRule) IngestTaskList(ctx context.Context, req *v1.RuleIngestTaskListReq) (res *v1.RuleIngestTaskListRes, err error) {
	return service.Rule().IngestTaskList(ctx, req)
}

func (c *cRule) IngestTaskEdit(ctx context.Context, req *v1.RuleIngestTaskEditReq) (res *v1.RuleIngestTaskEditRes, err error) {
	return service.Rule().IngestTaskEdit(ctx, req)
}

func (c *cRule) IngestTaskDelete(ctx context.Context, req *v1.RuleIngestTaskDeleteReq) (res *v1.RuleIngestTaskDeleteRes, err error) {
	err = service.Rule().IngestTaskDelete(ctx, req.Ids)
	return &v1.RuleIngestTaskDeleteRes{}, err
}

func (c *cRule) IngestTaskStatus(ctx context.Context, req *v1.RuleIngestTaskStatusReq) (res *v1.RuleIngestTaskStatusRes, err error) {
	err = service.Rule().SetIngestTaskStatus(ctx, req.Id, req.Status)
	return &v1.RuleIngestTaskStatusRes{}, err
}

func (c *cRule) IngestTaskTest(ctx context.Context, req *v1.RuleIngestTaskTestReq) (res *v1.RuleIngestTaskTestRes, err error) {
	return service.Rule().IngestTaskTest(ctx, req)
}

func (c *cRule) OutputSinkList(ctx context.Context, req *v1.RuleOutputSinkListReq) (res *v1.RuleOutputSinkListRes, err error) {
	return service.Rule().OutputSinkList(ctx, req)
}

func (c *cRule) OutputSinkEdit(ctx context.Context, req *v1.RuleOutputSinkEditReq) (res *v1.RuleOutputSinkEditRes, err error) {
	return service.Rule().OutputSinkEdit(ctx, req)
}

func (c *cRule) OutputSinkDelete(ctx context.Context, req *v1.RuleOutputSinkDeleteReq) (res *v1.RuleOutputSinkDeleteRes, err error) {
	err = service.Rule().OutputSinkDelete(ctx, req.Ids)
	return &v1.RuleOutputSinkDeleteRes{}, err
}

func (c *cRule) OutputSinkStatus(ctx context.Context, req *v1.RuleOutputSinkStatusReq) (res *v1.RuleOutputSinkStatusRes, err error) {
	err = service.Rule().SetOutputSinkStatus(ctx, req.Id, req.Status)
	return &v1.RuleOutputSinkStatusRes{}, err
}

func (c *cRule) OutputSinkTest(ctx context.Context, req *v1.RuleOutputSinkTestReq) (res *v1.RuleOutputSinkTestRes, err error) {
	return service.Rule().OutputSinkTest(ctx, req)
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

func (c *cRule) EventSchemaList(ctx context.Context, req *v1.RuleEventSchemaListReq) (res v1.RuleEventSchemaListRes, err error) {
	return service.Rule().EventSchemas(ctx, req)
}

func (c *cRule) EventSchemaEdit(ctx context.Context, req *v1.RuleEventSchemaEditReq) (res *v1.RuleEventSchemaEditRes, err error) {
	return service.Rule().EventSchemaEdit(ctx, req)
}

func (c *cRule) EventSchemaDelete(ctx context.Context, req *v1.RuleEventSchemaDeleteReq) (res *v1.RuleEventSchemaDeleteRes, err error) {
	err = service.Rule().EventSchemaDelete(ctx, req.Ids)
	return &v1.RuleEventSchemaDeleteRes{}, err
}

func (c *cRule) EventSchemaStatus(ctx context.Context, req *v1.RuleEventSchemaStatusReq) (res *v1.RuleEventSchemaStatusRes, err error) {
	err = service.Rule().SetEventSchemaStatus(ctx, req.Id, req.Status)
	return &v1.RuleEventSchemaStatusRes{}, err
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
