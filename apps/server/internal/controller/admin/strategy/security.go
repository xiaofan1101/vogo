package strategy

import (
	"context"

	v1 "vogo/api/admin/strategy"
	"vogo/internal/service"
)

var Security = cSecurity{}

type cSecurity struct{}

func (c *cSecurity) EventList(ctx context.Context, req *v1.SecurityEventListReq) (res *v1.SecurityEventListRes, err error) {
	return service.Security().EventList(ctx, req)
}

func (c *cSecurity) EventStatus(ctx context.Context, req *v1.SecurityEventStatusReq) (res *v1.SecurityEventStatusRes, err error) {
	err = service.Security().SetEventStatus(ctx, req)
	return &v1.SecurityEventStatusRes{}, err
}

func (c *cSecurity) BlockIpList(ctx context.Context, req *v1.SecurityBlockIpListReq) (res *v1.SecurityBlockIpListRes, err error) {
	return service.Security().BlockIpList(ctx, req)
}

func (c *cSecurity) BlockIpEdit(ctx context.Context, req *v1.SecurityBlockIpEditReq) (res *v1.SecurityBlockIpEditRes, err error) {
	return service.Security().BlockIpEdit(ctx, req)
}

func (c *cSecurity) BlockIpDelete(ctx context.Context, req *v1.SecurityBlockIpDeleteReq) (res *v1.SecurityBlockIpDeleteRes, err error) {
	err = service.Security().BlockIpDelete(ctx, req.Ids)
	return &v1.SecurityBlockIpDeleteRes{}, err
}

func (c *cSecurity) AccountUnlock(ctx context.Context, req *v1.SecurityAccountUnlockReq) (res *v1.SecurityAccountUnlockRes, err error) {
	err = service.Security().AccountUnlock(ctx, req)
	return &v1.SecurityAccountUnlockRes{}, err
}

func (c *cSecurity) Stats(ctx context.Context, req *v1.SecurityStatsReq) (res *v1.SecurityStatsRes, err error) {
	return service.Security().Stats(ctx, req)
}
