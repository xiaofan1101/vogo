package v1

// ChannelItem 支付渠道列表项
type ChannelItem struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	ManualConfirm bool   `json:"manualConfirm"`
}
