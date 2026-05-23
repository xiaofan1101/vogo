package member

import (
	"context"

	v1 "vogo/api/admin/member"
	"vogo/internal/service"
)

var Member = cMember{}

type cMember struct{}

func (c *cMember) List(ctx context.Context, req *v1.TenantMemberListReq) (res *v1.TenantMemberListRes, err error) {
	return service.Member().List(ctx, req)
}

func (c *cMember) Edit(ctx context.Context, req *v1.TenantMemberEditReq) (res *v1.TenantMemberEditRes, err error) {
	err = service.Member().Edit(ctx, req)
	return &v1.TenantMemberEditRes{}, err
}

func (c *cMember) Delete(ctx context.Context, req *v1.TenantMemberDeleteReq) (res *v1.TenantMemberDeleteRes, err error) {
	err = service.Member().Delete(ctx, req.Ids)
	return &v1.TenantMemberDeleteRes{}, err
}

func (c *cMember) SetStatus(ctx context.Context, req *v1.TenantMemberStatusReq) (res *v1.TenantMemberStatusRes, err error) {
	err = service.Member().SetStatus(ctx, req.Id, req.Status)
	return &v1.TenantMemberStatusRes{}, err
}

func (c *cMember) ResetPassword(ctx context.Context, req *v1.TenantMemberResetPasswordReq) (res *v1.TenantMemberResetPasswordRes, err error) {
	err = service.Member().ResetPassword(ctx, req.Id, req.Password)
	return &v1.TenantMemberResetPasswordRes{}, err
}

func (c *cMember) LevelList(ctx context.Context, req *v1.TenantMemberLevelListReq) (res *v1.TenantMemberLevelListRes, err error) {
	return service.Member().LevelList(ctx, req)
}

func (c *cMember) LevelEdit(ctx context.Context, req *v1.TenantMemberLevelEditReq) (res *v1.TenantMemberLevelEditRes, err error) {
	err = service.Member().LevelEdit(ctx, req)
	return &v1.TenantMemberLevelEditRes{}, err
}

func (c *cMember) LevelDelete(ctx context.Context, req *v1.TenantMemberLevelDeleteReq) (res *v1.TenantMemberLevelDeleteRes, err error) {
	err = service.Member().LevelDelete(ctx, req.Ids)
	return &v1.TenantMemberLevelDeleteRes{}, err
}

func (c *cMember) AdjustPoints(ctx context.Context, req *v1.TenantMemberPointsAdjustReq) (res *v1.TenantMemberPointsAdjustRes, err error) {
	err = service.Member().AdjustPoints(ctx, req)
	return &v1.TenantMemberPointsAdjustRes{}, err
}

func (c *cMember) PointsLogList(ctx context.Context, req *v1.TenantMemberPointsLogListReq) (res *v1.TenantMemberPointsLogListRes, err error) {
	return service.Member().PointsLogList(ctx, req)
}

func (c *cMember) LoginLogList(ctx context.Context, req *v1.TenantMemberLoginLogListReq) (res *v1.TenantMemberLoginLogListRes, err error) {
	return service.Member().LoginLogList(ctx, req)
}
