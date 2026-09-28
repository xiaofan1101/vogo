package system

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	api "vogo/api/admin/system"
	"vogo/internal/model"
	systemservice "vogo/internal/service/system"
)

var OpenAPI = cOpenAPI{}

type cOpenAPI struct{}

// Empty service results must remain JSON arrays for list and select consumers.
func openAPIListItems[T any](items any) ([]T, error) {
	var result []T
	if err := gconv.Scan(items, &result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []T{}
	}
	return result, nil
}

func (c *cOpenAPI) List(ctx context.Context, req *api.OpenAPIListReq) (*api.OpenAPIListRes, error) {
	items, err := systemservice.OpenAPIManagement().APIs(ctx)
	if err != nil {
		return nil, err
	}
	values, err := openAPIListItems[api.OpenAPIRegistrationItem](items)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPIListRes{Items: values}, nil
}
func (c *cOpenAPI) Groups(ctx context.Context, req *api.OpenAPIGroupListReq) (*api.OpenAPIGroupListRes, error) {
	items, err := systemservice.OpenAPIManagement().Groups(ctx)
	if err != nil {
		return nil, err
	}
	values, err := openAPIListItems[api.OpenAPIGroupItem](items)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPIGroupListRes{Items: values}, nil
}
func (c *cOpenAPI) Options(ctx context.Context, req *api.OpenAPIOptionsReq) (*api.OpenAPIOptionsRes, error) {
	items, err := systemservice.OpenAPIManagement().Options(ctx, req.Kind, req.Keyword, req.ParentId)
	if err != nil {
		return nil, err
	}
	values, err := openAPIListItems[api.OpenAPIOption](items)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPIOptionsRes{Items: values}, nil
}
func (c *cOpenAPI) SaveGroup(ctx context.Context, req *api.OpenAPIGroupSaveReq) (*api.OpenAPIGroupSaveRes, error) {
	var in model.OpenAPIGroupInput
	if err := gconv.Scan(req, &in); err != nil {
		return nil, err
	}
	id, err := systemservice.OpenAPIManagement().SaveGroup(ctx, in)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPIGroupSaveRes{Id: id}, nil
}
func (c *cOpenAPI) Save(ctx context.Context, req *api.OpenAPISaveReq) (*api.OpenAPISaveRes, error) {
	var in model.OpenAPIRegistrationInput
	if err := gconv.Scan(req, &in); err != nil {
		return nil, err
	}
	id, err := systemservice.OpenAPIManagement().SaveAPI(ctx, in)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPISaveRes{Id: id}, nil
}
func (c *cOpenAPI) DeleteGroup(ctx context.Context, req *api.OpenAPIGroupDeleteReq) (*api.OpenAPIGroupDeleteRes, error) {
	if err := systemservice.OpenAPIManagement().DeleteGroup(ctx, req.Id); err != nil {
		return nil, err
	}
	return &api.OpenAPIGroupDeleteRes{}, nil
}
func (c *cOpenAPI) Delete(ctx context.Context, req *api.OpenAPIDeleteReq) (*api.OpenAPIDeleteRes, error) {
	if err := systemservice.OpenAPIManagement().DeleteAPI(ctx, req.Id); err != nil {
		return nil, err
	}
	return &api.OpenAPIDeleteRes{}, nil
}
func (c *cOpenAPI) DeleteToken(ctx context.Context, req *api.OpenAPITokenDeleteReq) (*api.OpenAPITokenDeleteRes, error) {
	if err := systemservice.OpenAPIManagement().DeleteToken(ctx, req.Id); err != nil {
		return nil, err
	}
	return &api.OpenAPITokenDeleteRes{}, nil
}
func (c *cOpenAPI) Tokens(ctx context.Context, req *api.OpenAPITokenListReq) (*api.OpenAPITokenListRes, error) {
	items, total, err := systemservice.OpenAPIManagement().Tokens(ctx, req.Page, req.PageSize, req.Keyword)
	if err != nil {
		return nil, err
	}
	values, err := openAPIListItems[api.OpenAPITokenItem](items)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPITokenListRes{Items: values, Total: total}, nil
}
func (c *cOpenAPI) SaveToken(ctx context.Context, req *api.OpenAPITokenSaveReq) (*api.OpenAPITokenSaveRes, error) {
	var in model.OpenAPITokenInput
	if err := gconv.Scan(req, &in); err != nil {
		return nil, err
	}
	id, token, err := systemservice.OpenAPIManagement().SaveToken(ctx, in)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPITokenSaveRes{Id: id, Token: token}, nil
}
func (c *cOpenAPI) RotateToken(ctx context.Context, req *api.OpenAPITokenRotateReq) (*api.OpenAPITokenRotateRes, error) {
	token, err := systemservice.OpenAPIManagement().RotateToken(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &api.OpenAPITokenRotateRes{Token: token}, nil
}
