// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
)

type IMemberV1 interface {
	AvatarUpload(ctx context.Context, req *v1.AvatarUploadReq) (res *v1.AvatarUploadRes, err error)
	Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error)
	CSVImport(ctx context.Context, req *v1.CSVImportReq) (res *v1.CSVImportRes, err error)
	Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error)
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	ManageSecurity(ctx context.Context, req *v1.ManageSecurityReq) (res *v1.ManageSecurityRes, err error)
	ResetMfa(ctx context.Context, req *v1.ResetMfaReq) (res *v1.ResetMfaRes, err error)
	ResetPassword(ctx context.Context, req *v1.ResetPasswordReq) (res *v1.ResetPasswordRes, err error)
	Security(ctx context.Context, req *v1.SecurityReq) (res *v1.SecurityRes, err error)
	Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
