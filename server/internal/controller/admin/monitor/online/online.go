package online

import (
	onlinev1 "vogo/api/admin/monitor/online/v1"
	"vogo/internal/model"
)

func mapOnlineListOutput(output *model.OnlineListOutput) *onlinev1.GetListRes {
	items := make([]onlinev1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, onlinev1.Item{
			UserId: item.UserId, Username: item.Username, RealName: item.RealName,
			Ip: item.Ip, Location: item.Location, Browser: item.Browser, Os: item.Os, LoginTime: item.LoginTime,
		})
	}
	return &onlinev1.GetListRes{Items: items, Total: output.Total}
}
