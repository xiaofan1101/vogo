// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package channels

import (
	"context"

	"vogo/api/admin/system/channels/v1"
)

type IChannelsV1 interface {
	GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error)
	Options(ctx context.Context, req *v1.OptionsReq) (res *v1.OptionsRes, err error)
	Simulate(ctx context.Context, req *v1.SimulateReq) (res *v1.SimulateRes, err error)
	TestEmail(ctx context.Context, req *v1.TestEmailReq) (res *v1.TestEmailRes, err error)
	Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error)
	UpdateBot(ctx context.Context, req *v1.UpdateBotReq) (res *v1.UpdateBotRes, err error)
}
