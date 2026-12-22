package channels

import (
	channelsv1 "vogo/api/admin/commerce/channels/v1"
	"vogo/internal/model"
)

func paymentChannelListResponse(output *model.CommercePaymentChannelListOutput) *channelsv1.GetListRes {
	items := make([]channelsv1.ChannelItem, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, channelsv1.ChannelItem{
			Code: item.Code, Name: item.Name, ManualConfirm: item.ManualConfirm,
		})
	}
	return &channelsv1.GetListRes{Items: items}
}
