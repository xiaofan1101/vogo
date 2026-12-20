package loginlog

import (
	"context"

	"vogo/api/admin/member/loginlog/v1"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

func (c *ControllerV1) Alerts(ctx context.Context, req *v1.AlertsReq) (res *v1.AlertsRes, err error) {
	out, err := c.memberSvc.LoginAlerts(ctx, model.LoginAlertInput{
		Page: req.Page, PageSize: req.PageSize, Username: req.Username, Ip: req.Ip,
		AlertReason: req.AlertReason, BeginTime: req.BeginTime, EndTime: req.EndTime,
	})
	if err != nil {
		return nil, err
	}
	res = &v1.AlertsRes{
		Items: make([]v1.AlertItem, 0, len(out.Items)), Total: out.Total, TotalCapped: out.TotalCapped, AccountCount: out.AccountCount,
		DeviceCount: out.DeviceCount, LocationCount: out.LocationCount, BothCount: out.BothCount,
	}
	for _, item := range out.Items {
		res.Items = append(res.Items, v1.AlertItem{
			Id: item.Id, AccountId: item.AccountId, Username: item.Username, AlertReason: item.AlertReason,
			Ip: item.Ip, Location: item.Location, Browser: item.Browser, Os: item.Os,
			LoginTime: viewtime.Format(item.LoginTime),
		})
	}
	return res, nil
}
