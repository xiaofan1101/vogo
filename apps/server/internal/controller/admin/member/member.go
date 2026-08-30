package member

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/member"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/service"
)

var Member = cMember{}

type cMember struct{}

func (c *cMember) List(ctx context.Context, req *v1.TenantMemberListReq) (res *v1.TenantMemberListRes, err error) {
	output, err := service.Member().List(ctx, mapMemberListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberListOutput(output), nil
}

func (c *cMember) Edit(ctx context.Context, req *v1.TenantMemberEditReq) (res *v1.TenantMemberEditRes, err error) {
	err = service.Member().Edit(ctx, mapMemberEditInput(req))
	return &v1.TenantMemberEditRes{}, err
}

func (c *cMember) UploadAvatar(ctx context.Context, req *v1.TenantMemberAvatarUploadReq) (*v1.TenantMemberAvatarUploadRes, error) {
	output, err := service.Member().UploadAvatar(ctx, mapMemberAvatarUploadInput(req))
	if err != nil {
		return nil, err
	}
	return &v1.TenantMemberAvatarUploadRes{AttachmentId: output.AttachmentId, Url: output.URL}, nil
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
	r := ghttp.RequestFromCtx(ctx)
	download, size, err := service.Member().ExportCSV(ctx, model.MemberCSVExportInput{
		ActorUserId:         r.GetCtxVar(consts.CtxKeyUserId).Int64(),
		ActorSessionVersion: r.GetCtxVar(consts.CtxKeySessionVersion).Int64(),
		Keyword:             req.Keyword,
		Status:              req.Status,
		LevelId:             req.LevelId,
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = download.Close()
	}()
	r.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	r.Response.Header().Set("Content-Disposition", `attachment; filename="members.csv"`)
	r.Response.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	r.Response.Header().Set("Cache-Control", "no-store")
	r.Response.Header().Set("X-Content-Type-Options", "nosniff")
	return nil, download.WriteResponse(r.Response.RawWriter())
}

func (c *cMember) ImportCSV(ctx context.Context, req *v1.TenantMemberCSVImportReq) (*v1.TenantMemberCSVImportRes, error) {
	if req.File == nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "请选择 CSV 文件")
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
	output, err := service.Member().LevelList(ctx, mapMemberLevelListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberLevelListOutput(output), nil
}

func (c *cMember) LevelEdit(ctx context.Context, req *v1.TenantMemberLevelEditReq) (res *v1.TenantMemberLevelEditRes, err error) {
	err = service.Member().LevelEdit(ctx, mapMemberLevelEditInput(req))
	return &v1.TenantMemberLevelEditRes{}, err
}

func (c *cMember) LevelDelete(ctx context.Context, req *v1.TenantMemberLevelDeleteReq) (res *v1.TenantMemberLevelDeleteRes, err error) {
	err = service.Member().LevelDelete(ctx, req.Ids)
	return &v1.TenantMemberLevelDeleteRes{}, err
}

func (c *cMember) AdjustPoints(ctx context.Context, req *v1.TenantMemberPointsAdjustReq) (res *v1.TenantMemberPointsAdjustRes, err error) {
	err = service.Member().AdjustPoints(ctx, mapMemberPointsAdjustInput(req))
	return &v1.TenantMemberPointsAdjustRes{}, err
}

func (c *cMember) PointsLogList(ctx context.Context, req *v1.TenantMemberPointsLogListReq) (res *v1.TenantMemberPointsLogListRes, err error) {
	output, err := service.Member().PointsLogList(ctx, mapMemberPointsLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberPointsLogListOutput(output), nil
}

func (c *cMember) LoginLogList(ctx context.Context, req *v1.TenantMemberLoginLogListReq) (res *v1.TenantMemberLoginLogListRes, err error) {
	output, err := service.Member().LoginLogList(ctx, mapMemberLoginLogListInput(req))
	if err != nil {
		return nil, err
	}
	return mapMemberLoginLogListOutput(output), nil
}
