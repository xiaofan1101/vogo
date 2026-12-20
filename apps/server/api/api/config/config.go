// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package config

import (
	"context"

	"vogo/api/api/config/v1"
)

type IConfigV1 interface {
	Config(ctx context.Context, req *v1.ConfigReq) (res *v1.ConfigRes, err error)
	Notifications(ctx context.Context, req *v1.NotificationsReq) (res *v1.NotificationsRes, err error)
	RawConfig(ctx context.Context, req *v1.RawConfigReq) (res *v1.RawConfigRes, err error)
}
