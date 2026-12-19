package member

import (
	"context"

	v1 "vogo/api/admin/member"
	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/service/accountsecurity"
	memberservice "vogo/internal/service/member"
)

var Member = cMember{}

type cMember struct{}

func (c *cMember) List(ctx context.Context, req *v1.TenantMemberListReq) (res *v1.TenantMemberListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "member", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := memberservice.Member().List(ctx, mapMemberListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberListOutput(output), nil
}

func (c *cMember) Edit(ctx context.Context, req *v1.TenantMemberEditReq) (res *v1.TenantMemberEditRes, err error) {
	err = memberservice.Member().Edit(ctx, mapMemberEditInput(req))
	return &v1.TenantMemberEditRes{}, err
}

func (c *cMember) UploadAvatar(ctx context.Context, req *v1.TenantMemberAvatarUploadReq) (*v1.TenantMemberAvatarUploadRes, error) {
	output, err := memberservice.Member().UploadAvatar(ctx, mapMemberAvatarUploadInput(req))
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberAvatarUploadRes{AttachmentId: output.AttachmentId, Url: output.URL}, nil
}

func (c *cMember) Delete(ctx context.Context, req *v1.TenantMemberDeleteReq) (res *v1.TenantMemberDeleteRes, err error) {
	err = memberservice.Member().Delete(ctx, req.Ids)
	return &v1.TenantMemberDeleteRes{}, err
}

func (c *cMember) SetStatus(ctx context.Context, req *v1.TenantMemberStatusReq) (res *v1.TenantMemberStatusRes, err error) {
	err = memberservice.Member().SetStatus(ctx, req.Ids, req.Status)
	return &v1.TenantMemberStatusRes{}, err
}

func (c *cMember) ResetPassword(ctx context.Context, req *v1.TenantMemberResetPasswordReq) (res *v1.TenantMemberResetPasswordRes, err error) {
	err = memberservice.Member().ResetPassword(ctx, req.Id, req.Password)
	if err == nil {
		accountsecurity.RecordCompleted(ctx, true, "reset-password", req.Id)
	}
	return &v1.TenantMemberResetPasswordRes{}, err
}

func (c *cMember) ResetMfa(ctx context.Context, req *v1.TenantMemberResetMfaReq) (res *v1.TenantMemberResetMfaRes, err error) {
	if err = memberservice.Member().ResetMfa(ctx, req.Id, req.OperatorCode); err != nil {
		return nil, err
	}
	accountsecurity.RecordCompleted(ctx, true, "reset-mfa", req.Id)
	return &v1.TenantMemberResetMfaRes{}, nil
}

func (c *cMember) ImportCSV(ctx context.Context, req *v1.TenantMemberCSVImportReq) (*v1.TenantMemberCSVImportRes, error) {
	if req.File == nil {
		return nil, inputerror.New(consts.CodeParamMissing, "member.csv_file_required")
	}
	file, err := req.File.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result, err := memberservice.Member().ImportCSV(ctx, file)
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberCSVImportRes{Imported: result.Imported, Failed: result.Failed, Errors: result.Errors}, nil
}

func (c *cMember) LevelList(ctx context.Context, req *v1.TenantMemberLevelListReq) (res *v1.TenantMemberLevelListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberLevel", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	output, err := memberservice.Member().LevelList(ctx, mapMemberLevelListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberLevelListOutput(output), nil
}

func (c *cMember) LevelEdit(ctx context.Context, req *v1.TenantMemberLevelEditReq) (res *v1.TenantMemberLevelEditRes, err error) {
	err = memberservice.Member().LevelEdit(ctx, mapMemberLevelEditInput(req))
	return &v1.TenantMemberLevelEditRes{}, err
}

func (c *cMember) LevelDelete(ctx context.Context, req *v1.TenantMemberLevelDeleteReq) (res *v1.TenantMemberLevelDeleteRes, err error) {
	err = memberservice.Member().LevelDelete(ctx, req.Ids)
	return &v1.TenantMemberLevelDeleteRes{}, err
}

func (c *cMember) LevelStatus(ctx context.Context, req *v1.TenantMemberLevelStatusReq) (res *v1.TenantMemberLevelStatusRes, err error) {
	err = memberservice.Member().LevelStatus(ctx, req.Ids, req.Status)
	return &v1.TenantMemberLevelStatusRes{}, err
}

func (c *cMember) AdjustPoints(ctx context.Context, req *v1.TenantMemberPointsAdjustReq) (res *v1.TenantMemberPointsAdjustRes, err error) {
	output, err := memberservice.Member().AdjustPoints(ctx, mapMemberPointsAdjustInput(req))
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberPointsAdjustRes{LogID: output.LogID, Balance: output.Balance}, nil
}

func (c *cMember) PointsLogList(ctx context.Context, req *v1.TenantMemberPointsLogListReq) (res *v1.TenantMemberPointsLogListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberPointsLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := memberservice.Member().PointsLogList(ctx, mapMemberPointsLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberPointsLogListOutput(output), nil
}

func (c *cMember) LoginLogList(ctx context.Context, req *v1.TenantMemberLoginLogListReq) (res *v1.TenantMemberLoginLogListRes, err error) {
	ctx, sortErr := listfilter.WithSort(ctx, "memberLoginLog", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	output, err := memberservice.Member().LoginLogList(ctx, mapMemberLoginLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberLoginLogListOutput(output), nil
}
