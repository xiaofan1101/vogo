// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package lockscreen

import (
	"context"

	"vogo/api/admin/system/lockscreen/v1"
)

type ILockscreenV1 interface {
	Background(ctx context.Context, req *v1.BackgroundReq) (res *v1.BackgroundRes, err error)
	Images(ctx context.Context, req *v1.ImagesReq) (res *v1.ImagesRes, err error)
	Preferences(ctx context.Context, req *v1.PreferencesReq) (res *v1.PreferencesRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
