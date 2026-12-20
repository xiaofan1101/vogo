// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package monitor

import (
	"context"

	"vogo/api/admin/monitor/monitor/v1"
)

type IMonitorV1 interface {
	HostTrend(ctx context.Context, req *v1.HostTrendReq) (res *v1.HostTrendRes, err error)
	Overview(ctx context.Context, req *v1.OverviewReq) (res *v1.OverviewRes, err error)
	ServerInfo(ctx context.Context, req *v1.ServerInfoReq) (res *v1.ServerInfoRes, err error)
}
