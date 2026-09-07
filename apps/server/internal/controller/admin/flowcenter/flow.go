package flowcenter

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	api "vogo/api/admin/flowcenter"
	fm "vogo/internal/model/flowcenter"
	service "vogo/internal/service/flowcenter"
)

type Controller struct{}

var FlowCenter = Controller{}

func convert[T any](v any) (T, error) { var out T; err := gconv.Struct(v, &out); return out, err }
func reply[T any](v any, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	out, e := convert[T](v)
	return &out, e
}
func (c *Controller) Definitions(ctx context.Context, r *api.FlowDefinitionsReq) (*api.FlowDefinitionsRes, error) {
	items, total, e := service.FlowCenter().Definitions(ctx, fm.Query(r.Query))
	return reply[api.FlowDefinitionsRes](struct {
		Items []fm.Definition
		Total int
	}{items, total}, e)
}
func (c *Controller) Definition(ctx context.Context, r *api.FlowDefinitionReq) (*api.FlowDefinitionRes, error) {
	d, v, e := service.FlowCenter().Definition(ctx, r.ID, r.Launch)
	return reply[api.FlowDefinitionRes](struct {
		Definition fm.Definition
		Versions   []fm.Version
	}{d, v}, e)
}
func (c *Controller) SaveDefinition(ctx context.Context, r *api.FlowSaveDefinitionReq) (*api.FlowSaveDefinitionRes, error) {
	in, e := convert[fm.DefinitionInput](r)
	if e != nil {
		return nil, e
	}
	id, e := service.FlowCenter().SaveDefinition(ctx, in)
	return &api.FlowSaveDefinitionRes{ID: id}, e
}
func (c *Controller) Publish(ctx context.Context, r *api.FlowPublishReq) (*api.FlowPublishRes, error) {
	return &api.FlowPublishRes{}, service.FlowCenter().Publish(ctx, r.ID, r.Revision)
}
func (c *Controller) Options(ctx context.Context, r *api.FlowOptionsReq) (*api.FlowOptionsRes, error) {
	items, e := service.FlowCenter().Options(ctx, r.Kind, r.Keyword)
	return reply[api.FlowOptionsRes](struct{ Items []fm.Option }{items}, e)
}
func (c *Controller) Instances(ctx context.Context, r *api.FlowInstancesReq) (*api.FlowInstancesRes, error) {
	items, total, e := service.FlowCenter().Instances(ctx, fm.Query(r.Query))
	return reply[api.FlowInstancesRes](struct {
		Items []fm.Instance
		Total int
	}{items, total}, e)
}
func (c *Controller) Detail(ctx context.Context, r *api.FlowDetailReq) (*api.FlowDetailRes, error) {
	d, e := service.FlowCenter().Detail(ctx, r.ID, fm.DetailPages(r.DetailPages))
	return reply[api.FlowDetailRes](d, e)
}
func (c *Controller) Start(ctx context.Context, r *api.FlowStartReq) (*api.FlowStartRes, error) {
	in, e := convert[fm.StartInput](r)
	if e != nil {
		return nil, e
	}
	id, e := service.FlowCenter().StartInstance(ctx, in)
	return &api.FlowStartRes{ID: id}, e
}
func (c *Controller) Action(ctx context.Context, r *api.FlowActionReq) (*api.FlowActionRes, error) {
	in, e := convert[fm.ActionInput](r)
	if e != nil {
		return nil, e
	}
	return &api.FlowActionRes{}, service.FlowCenter().Act(ctx, in)
}
func (c *Controller) Runtime(ctx context.Context, _ *api.FlowRuntimeReq) (*api.FlowRuntimeRes, error) {
	d, e := service.FlowCenter().Runtime(ctx)
	return reply[api.FlowRuntimeRes](d, e)
}
func (c *Controller) SaveRuntime(ctx context.Context, r *api.FlowSaveRuntimeReq) (*api.FlowSaveRuntimeRes, error) {
	return &api.FlowSaveRuntimeRes{}, service.FlowCenter().SaveRuntime(ctx, fm.Runtime(r.Runtime))
}
func (c *Controller) Delegation(ctx context.Context, _ *api.FlowDelegationReq) (*api.FlowDelegationRes, error) {
	d, e := service.FlowCenter().Delegation(ctx)
	return reply[api.FlowDelegationRes](d, e)
}
func (c *Controller) SaveDelegation(ctx context.Context, r *api.FlowSaveDelegationReq) (*api.FlowSaveDelegationRes, error) {
	return &api.FlowSaveDelegationRes{}, service.FlowCenter().SaveDelegation(ctx, fm.Delegation(r.Delegation))
}
func (c *Controller) Health(ctx context.Context, r *api.FlowHealthReq) (*api.FlowHealthRes, error) {
	d, n, e := service.FlowCenter().Health(ctx, fm.Query(r.Query))
	return reply[api.FlowHealthRes](struct {
		Items []fm.Issue
		Total int
	}{d, n}, e)
}
