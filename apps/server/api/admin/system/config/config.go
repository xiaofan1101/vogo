// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package config

import (
	"context"

	"vogo/api/admin/system/config/v1"
)

type IConfigV1 interface {
	Settings(ctx context.Context, req *v1.SettingsReq) (res *v1.SettingsRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
}
