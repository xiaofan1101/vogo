// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package config

import (
	"context"

	"vogo/api/admin/system/config/v1"
)

type IConfigV1 interface {
	SecuritySettings(ctx context.Context, req *v1.SecuritySettingsReq) (res *v1.SecuritySettingsRes, err error)
	SecurityUpdate(ctx context.Context, req *v1.SecurityUpdateReq) (res *v1.SecurityUpdateRes, err error)
	Settings(ctx context.Context, req *v1.SettingsReq) (res *v1.SettingsRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
