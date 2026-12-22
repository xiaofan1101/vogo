// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package config

import (
	"context"

	"vogo/api/admin/bot/config/v1"
)

type IConfigV1 interface {
	BindStatus(ctx context.Context, req *v1.BindStatusReq) (res *v1.BindStatusRes, err error)
	CancelBind(ctx context.Context, req *v1.CancelBindReq) (res *v1.CancelBindRes, err error)
	Check(ctx context.Context, req *v1.CheckReq) (res *v1.CheckRes, err error)
	CreateGroup(ctx context.Context, req *v1.CreateGroupReq) (res *v1.CreateGroupRes, err error)
	Groups(ctx context.Context, req *v1.GroupsReq) (res *v1.GroupsRes, err error)
	ResetLookups(ctx context.Context, req *v1.ResetLookupsReq) (res *v1.ResetLookupsRes, err error)
	StartBind(ctx context.Context, req *v1.StartBindReq) (res *v1.StartBindRes, err error)
	TestSend(ctx context.Context, req *v1.TestSendReq) (res *v1.TestSendRes, err error)
}
