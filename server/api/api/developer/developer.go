// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package developer

import (
	"context"

	"vogo/api/api/developer/v1"
)

type IDeveloperV1 interface {
	App(ctx context.Context, req *v1.AppReq) (res *v1.AppRes, err error)
	AppCreate(ctx context.Context, req *v1.AppCreateReq) (res *v1.AppCreateRes, err error)
	AppDelete(ctx context.Context, req *v1.AppDeleteReq) (res *v1.AppDeleteRes, err error)
	AppRequest(ctx context.Context, req *v1.AppRequestReq) (res *v1.AppRequestRes, err error)
	AppUpdate(ctx context.Context, req *v1.AppUpdateReq) (res *v1.AppUpdateRes, err error)
	Apps(ctx context.Context, req *v1.AppsReq) (res *v1.AppsRes, err error)
	Doc(ctx context.Context, req *v1.DocReq) (res *v1.DocRes, err error)
	Docs(ctx context.Context, req *v1.DocsReq) (res *v1.DocsRes, err error)
	Logs(ctx context.Context, req *v1.LogsReq) (res *v1.LogsRes, err error)
	Profile(ctx context.Context, req *v1.ProfileReq) (res *v1.ProfileRes, err error)
	ProfileSave(ctx context.Context, req *v1.ProfileSaveReq) (res *v1.ProfileSaveRes, err error)
	TokenCreate(ctx context.Context, req *v1.TokenCreateReq) (res *v1.TokenCreateRes, err error)
	TokenDelete(ctx context.Context, req *v1.TokenDeleteReq) (res *v1.TokenDeleteRes, err error)
	TokenRotate(ctx context.Context, req *v1.TokenRotateReq) (res *v1.TokenRotateRes, err error)
	Tokens(ctx context.Context, req *v1.TokensReq) (res *v1.TokensRes, err error)
	Usage(ctx context.Context, req *v1.UsageReq) (res *v1.UsageRes, err error)
}
