package system

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	api "vogo/api/admin/system"
	"vogo/internal/model"
	systemidentity "vogo/internal/service/system/identity"
)

var IdentitySource = cIdentitySource{}

type cIdentitySource struct{}

func (c *cIdentitySource) List(ctx context.Context, in *api.IdentityListReq) (*api.IdentityListRes, error) {
	items, total, err := systemidentity.IdentitySource().List(ctx, identityQuery(in.IdentityQuery))
	if err != nil {
		return nil, err
	}
	return identityDTO[api.IdentityListRes](struct {
		Items []model.IdentitySourceItem
		Total int
	}{items, total})
}
func (c *cIdentitySource) Detail(ctx context.Context, in *api.IdentityDetailReq) (*api.IdentityDetailRes, error) {
	item, err := systemidentity.IdentitySource().Detail(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	return identityDTO[api.IdentityDetailRes](item)
}
func (c *cIdentitySource) Save(ctx context.Context, in *api.IdentitySaveReq) (*api.IdentitySaveRes, error) {
	var input model.IdentitySourceInput
	if err := gconv.Struct(in.IdentitySourceInput, &input); err != nil {
		return nil, err
	}
	id, err := systemidentity.IdentitySource().Save(ctx, input)
	return &api.IdentitySaveRes{Id: id}, err
}
func (c *cIdentitySource) Delete(ctx context.Context, in *api.IdentityDeleteReq) (*api.IdentityDeleteRes, error) {
	return &api.IdentityDeleteRes{}, systemidentity.IdentitySource().Delete(ctx, in.Id)
}
func (c *cIdentitySource) Status(ctx context.Context, in *api.IdentityStatusReq) (*api.IdentityStatusRes, error) {
	return &api.IdentityStatusRes{}, systemidentity.IdentitySource().SetStatus(ctx, in.Id, in.Version, in.Status)
}
func (c *cIdentitySource) Test(ctx context.Context, in *api.IdentityTestReq) (*api.IdentityTestRes, error) {
	msg, err := systemidentity.IdentitySource().Test(ctx, in.Id, in.Username, in.Password)
	return &api.IdentityTestRes{Message: msg}, err
}
func (c *cIdentitySource) Preview(ctx context.Context, in *api.IdentityPreviewReq) (*api.IdentityPreviewRes, error) {
	id, err := systemidentity.IdentitySource().Preview(ctx, in.Id)
	return &api.IdentityPreviewRes{Id: id}, err
}
func (c *cIdentitySource) Apply(ctx context.Context, in *api.IdentityApplyReq) (*api.IdentityApplyRes, error) {
	return &api.IdentityApplyRes{}, systemidentity.IdentitySource().Apply(ctx, in.Id)
}
func (c *cIdentitySource) Accounts(ctx context.Context, in *api.IdentityAccountsReq) (*api.IdentityAccountsRes, error) {
	items, total, err := systemidentity.IdentitySource().Accounts(ctx, identityQuery(in.IdentityQuery))
	if err != nil {
		return nil, err
	}
	return identityDTO[api.IdentityAccountsRes](struct {
		Items []model.IdentityAccount
		Total int
	}{items, total})
}
func (c *cIdentitySource) Bind(ctx context.Context, in *api.IdentityBindReq) (*api.IdentityBindRes, error) {
	return &api.IdentityBindRes{}, systemidentity.IdentitySource().Bind(ctx, in.Id, in.UserId)
}
func (c *cIdentitySource) Revoke(ctx context.Context, in *api.IdentityRevokeReq) (*api.IdentityRevokeRes, error) {
	return &api.IdentityRevokeRes{}, systemidentity.IdentitySource().Revoke(ctx, in.Id)
}
func (c *cIdentitySource) Runs(ctx context.Context, in *api.IdentityRunsReq) (*api.IdentityRunsRes, error) {
	items, total, err := systemidentity.IdentitySource().Runs(ctx, identityQuery(in.IdentityQuery))
	if err != nil {
		return nil, err
	}
	return identityDTO[api.IdentityRunsRes](struct {
		Items []model.IdentitySyncRun
		Total int
	}{items, total})
}
func (c *cIdentitySource) Items(ctx context.Context, in *api.IdentityItemsReq) (*api.IdentityItemsRes, error) {
	items, total, err := systemidentity.IdentitySource().Items(ctx, identityQuery(in.IdentityQuery))
	if err != nil {
		return nil, err
	}
	return identityDTO[api.IdentityItemsRes](struct {
		Items []model.IdentitySyncItem
		Total int
	}{items, total})
}

func identityDTO[T any](value any) (*T, error) {
	var output T
	err := gconv.Struct(value, &output)
	return &output, err
}
func identityQuery(q api.IdentityQuery) model.IdentityQuery {
	return model.IdentityQuery{Page: q.Page, PageSize: q.PageSize, SourceId: q.SourceId, RunId: q.RunId, Status: q.Status, Keyword: q.Keyword}
}

func (c *cIdentitySource) Metadata(ctx context.Context, in *api.IdentityMetadataReq) (*api.IdentityMetadataRes, error) {
	data, err := systemidentity.IdentitySource().Metadata(ctx, in.Id)
	return &api.IdentityMetadataRes{XML: data}, err
}

func (c *cIdentitySource) OrganizationUnits(ctx context.Context, in *api.IdentityOrganizationUnitsReq) (*api.IdentityOrganizationUnitsRes, error) {
	items, err := systemidentity.IdentitySource().OrganizationUnits(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	return identityDTO[api.IdentityOrganizationUnitsRes](struct{ Items []model.IdentityOrgUnit }{items})
}
