package member

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/member"
	"vogo/internal/model"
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

func (c *cMember) UploadAvatar(ctx context.Context, req *v1.TenantMemberAvatarUploadReq) (*v1.TenantMemberAvatarUploadRes, error) {
	attachmentId, url, err := service.Member().UploadAvatar(ctx, req.File)
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberAvatarUploadRes{AttachmentId: attachmentId, Url: url}, nil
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

func (c *cMember) ExportCSV(ctx context.Context, req *v1.TenantMemberCSVExportReq) (*v1.TenantMemberCSVExportRes, error) {
	content, err := service.Member().ExportCSV(ctx, model.MemberCSVExportInput{
		Keyword: req.Keyword,
		Status:  req.Status,
		LevelId: req.LevelId,
	})
	if err != nil {
		return nil, err
	}
	r := ghttp.RequestFromCtx(ctx)
	r.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	r.Response.Header().Set("Content-Disposition", `attachment; filename="members.csv"`)
	r.Response.Write(content)
	return nil, nil
}

func (c *cMember) ImportCSV(ctx context.Context, req *v1.TenantMemberCSVImportReq) (*v1.TenantMemberCSVImportRes, error) {
	if req.File == nil {
		return nil, fmt.Errorf("请选择 CSV 文件")
	}
	file, err := req.File.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	result, err := service.Member().ImportCSV(ctx, file)
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberCSVImportRes{Imported: result.Imported, Failed: result.Failed, Errors: result.Errors}, nil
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
