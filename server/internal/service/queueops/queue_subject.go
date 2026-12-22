package queueops

import "vogo/internal/service/system/exporttask"

// 队列摘要里的代码（告警渠道、导出类型）到名称编码的对照。渠道名称与前端 alertChannelOptions 一致。
var (
	deliveryChannelNames = map[string]string{
		"inbox":   "queue_ops.channel_inbox",
		"email":   "queue_ops.channel_email",
		"webhook": "queue_ops.channel_webhook",
		"bot":     "queue_ops.channel_bot",
	}
	exportTypeNames = exporttask.TypeNameKeys()
)
