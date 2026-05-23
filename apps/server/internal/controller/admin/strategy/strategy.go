package strategy

import (
	"context"

	v1 "vogo/api/admin/strategy"
	"vogo/internal/service"
)

var Strategy = cStrategy{}

type cStrategy struct{}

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
